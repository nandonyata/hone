package runner

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"hone/internal/catalog"
)

const (
	TokenHeader  = "Authorization"
	JobTimeout   = 80 * time.Second
	caseTimeout  = 17 * time.Second
	outputLimit  = 8 * 1024
	sandboxLabel = "io.hone.sandbox=1"
)

var (
	ErrUnavailable = errors.New("runner unavailable")
	ErrBusy        = errors.New("runner is busy")
)

type Job struct {
	Track     string `json:"track"`
	Challenge string `json:"challenge"`
	Source    string `json:"source"`
	Submit    bool   `json:"submit"`
}

type Check struct {
	Label   string `json:"label"`
	Passed  bool   `json:"passed"`
	Message string `json:"message"`
	Output  string `json:"output,omitempty"`
	Want    string `json:"want,omitempty"`
}

type Result struct {
	Passed bool    `json:"passed"`
	Checks []Check `json:"checks"`
}

type Judge interface {
	Grade(context.Context, Job) (Result, error)
}

type Docker struct {
	Catalog *catalog.Catalog
	runtime string
	slots   chan struct{}
	images  map[string]string
}

func NewDocker(ctx context.Context, c *catalog.Catalog) (*Docker, error) {
	const required = `{{range $name, $runtime := .Runtimes}}{{if and (eq $name "runsc") $.MemoryLimit $.SwapLimit $.CPUCfsQuota $.PidsLimit}}yes{{end}}{{end}}`
	out, err := exec.CommandContext(ctx, "docker", "info", "--format", required).Output()
	if err != nil || strings.TrimSpace(string(out)) != "yes" {
		return nil, errors.New("Docker must have gVisor (runsc) and CPU, memory, swap, and process limits enabled")
	}
	judge, err := newDocker(ctx, c, "runsc")
	if err != nil {
		return nil, err
	}
	// One worker owns the daemon's Hone sandboxes. Clear any left by a worker crash.
	out, err = exec.CommandContext(ctx, "docker", "ps", "-aq", "--filter", "label="+sandboxLabel).Output()
	if err != nil {
		return nil, fmt.Errorf("list previous Hone sandboxes: %w", err)
	}
	for _, id := range strings.Fields(string(out)) {
		if err := exec.CommandContext(ctx, "docker", "rm", "-f", "-v", id).Run(); err != nil {
			return nil, fmt.Errorf("remove previous Hone sandbox %s: %w", id, err)
		}
	}
	return judge, nil
}

func newDocker(ctx context.Context, c *catalog.Catalog, runtime string) (*Docker, error) {
	images := make(map[string]string)
	for _, track := range c.Tracks {
		out, err := exec.CommandContext(ctx, "docker", "image", "inspect", track.Image).Output()
		if err != nil {
			return nil, fmt.Errorf("track %s: image %s is unavailable", track.ID, track.Image)
		}
		var entries []struct {
			ID     string `json:"Id"`
			Config struct {
				Volumes map[string]any
			}
		}
		if err := json.Unmarshal(out, &entries); err != nil || len(entries) != 1 || !strings.HasPrefix(entries[0].ID, "sha256:") {
			return nil, fmt.Errorf("track %s: could not resolve local image ID", track.ID)
		}
		if len(entries[0].Config.Volumes) != 0 {
			return nil, fmt.Errorf("track %s: sandbox images cannot declare writable volumes", track.ID)
		}
		images[track.Image] = entries[0].ID
	}
	return &Docker{Catalog: c, runtime: runtime, slots: make(chan struct{}, 2), images: images}, nil
}

func (d *Docker) Grade(ctx context.Context, job Job) (Result, error) {
	track, challenge := d.Catalog.Find(job.Track, job.Challenge)
	if track == nil || strings.TrimSpace(job.Source) == "" || len(job.Source) > catalog.MaxSource {
		return Result{}, fmt.Errorf("invalid job")
	}
	select {
	case d.slots <- struct{}{}:
		defer func() { <-d.slots }()
	default:
		return Result{}, ErrBusy
	}
	result := Result{Passed: true}
	for i, sample := range challenge.Public {
		check, err := d.check(ctx, track.Image, challenge.Settings, job.Source, sample)
		if err != nil {
			return Result{}, err
		}
		check.Label = fmt.Sprintf("Example %d", i+1)
		check.Want = sample.Want
		result.Checks = append(result.Checks, check)
		result.Passed = result.Passed && check.Passed
	}
	if job.Submit && result.Passed {
		for i, sample := range challenge.Hidden {
			check, err := d.check(ctx, track.Image, challenge.Settings, job.Source, sample)
			if err != nil {
				return Result{}, err
			}
			hidden := Check{Label: fmt.Sprintf("Hidden check %d", i+1), Passed: check.Passed, Message: "Passed."}
			if !check.Passed {
				hidden.Message = "Did not pass. Check the instructions and consider edge cases."
			}
			result.Checks = append(result.Checks, hidden)
			result.Passed = result.Passed && hidden.Passed
		}
	}
	return result, nil
}

func sandboxArgs(runtime, name, image, settings string, sample catalog.Case) []string {
	return []string{"create", "--name", name, "--label", sandboxLabel, "--pull=never", "--runtime", runtime,
		"--network=none", "--ipc=none", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges",
		"--user=10001:10001", "--cpus=1", "--memory=384m", "--memory-swap=384m", "--pids-limit=96",
		"--ulimit=nproc=96:96", "--ulimit=nofile=256:256", "--ulimit=core=0:0", "--log-driver=none",
		"--tmpfs=/work:rw,exec,nosuid,nodev,size=192m,uid=10001,gid=10001,mode=0700",
		"--tmpfs=/tmp:rw,noexec,nosuid,nodev,size=32m,mode=1777", "-i",
		image, settings, sample.Input, sample.Setup, sample.Check}
}

func (d *Docker) check(parent context.Context, image, settings, source string, sample catalog.Case) (Check, error) {
	ctx, cancel := context.WithTimeout(parent, caseTimeout)
	defer cancel()
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Check{}, err
	}
	name := "hone-job-" + hex.EncodeToString(id[:])
	created, err := exec.CommandContext(ctx, "docker", sandboxArgs(d.runtime, name, d.images[image], settings, sample)...).CombinedOutput()
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		out, err := exec.CommandContext(cleanup, "docker", "rm", "-f", "-v", name).CombinedOutput()
		if err != nil && !strings.Contains(string(out), "No such container") {
			log.Printf("sandbox cleanup failed for %s: %v", name, err)
		}
	}()
	if err != nil {
		log.Printf("create sandbox: %v: %s", err, created)
		return Check{}, ErrUnavailable
	}
	cmd := exec.CommandContext(ctx, "docker", "start", "-ai", name)
	cmd.WaitDelay = time.Second
	cmd.Stdin = strings.NewReader(source)
	stdout, stderr := limitedOutput{stop: cancel}, limitedOutput{stop: cancel}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if parent.Err() != nil {
		return Check{}, parent.Err()
	}
	if stdout.exceeded || stderr.exceeded {
		return Check{Message: "Output limit exceeded."}, nil
	}
	if ctx.Err() != nil {
		return Check{Message: "Time limit exceeded."}, nil
	}
	if err != nil {
		// docker start returns its own status; inspect the container for the program status.
		state, inspectErr := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.Status}} {{.State.ExitCode}}", name).Output()
		fields := strings.Fields(string(state))
		if inspectErr != nil || len(fields) != 2 || fields[0] != "exited" {
			log.Printf("start sandbox: %v: %s", err, stderr.String())
			return Check{}, ErrUnavailable
		}
		code, _ := strconv.Atoi(fields[1])
		if code == 11 || code == 125 || code == 126 || code == 127 {
			log.Printf("sandbox adapter failed (exit %d): %s", code, stderr.String())
			return Check{}, ErrUnavailable
		}
		return Check{Message: "The solution could not complete.", Output: stderr.String()}, nil
	}
	output := strings.TrimSpace(stdout.String())
	if output == strings.TrimSpace(sample.Want) {
		return Check{Passed: true, Message: "Passed.", Output: output}, nil
	}
	return Check{Message: "Output differs from expected.", Output: output}, nil
}

type limitedOutput struct {
	buffer   bytes.Buffer
	exceeded bool
	stop     context.CancelFunc
}

func (w *limitedOutput) String() string { return w.buffer.String() }

func (w *limitedOutput) Write(p []byte) (int, error) {
	if len(p) > outputLimit-w.buffer.Len() {
		w.exceeded = true
		w.stop()
		return len(p), nil
	}
	return w.buffer.Write(p)
}
