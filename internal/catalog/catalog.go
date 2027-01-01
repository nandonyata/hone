package catalog

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const MaxSource = 32 * 1024

var Levels = []string{"basic", "intermediate", "advanced", "beyond"}
var slug = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
var image = regexp.MustCompile(`^[a-z0-9][a-z0-9./:_@-]*$`)

type Case struct {
	Input     string `json:"input"`
	Setup     string `json:"setup"`
	SetupFile string `json:"setup_file"`
	Check     string `json:"check"`
	Want      string `json:"want"`
}

type Example struct {
	Given string `json:"given"`
	Want  string `json:"want"`
}

type Challenge struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Level       string    `json:"level"`
	Concept     string    `json:"concept"`
	Description string    `json:"description"`
	Starter     string    `json:"starter"`
	Filename    string    `json:"filename,omitempty"`
	Examples    []Example `json:"examples"`
	Settings    string    `json:"-"`
	Public      []Case    `json:"-"`
	Hidden      []Case    `json:"-"`
}

type Track struct {
	ID         string      `json:"id"`
	Title      string      `json:"title"`
	Kind       string      `json:"kind"`
	Language   string      `json:"language"`
	Filename   string      `json:"filename"`
	Image      string      `json:"-"`
	Challenges []Challenge `json:"challenges"`
}

type Catalog struct {
	Tracks []Track
}

func Load(dir string) (*Catalog, error) {
	return load(os.DirFS(dir))
}

func load(files fs.FS) (*Catalog, error) {
	paths, err := fs.Glob(files, "*/track.json")
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no tracks found")
	}
	result := &Catalog{}
	for _, path := range paths {
		var manifest struct {
			Track
			Version int `json:"version"`
			Entries []struct {
				Challenge
				Settings string `json:"settings"`
				Public   []Case `json:"public"`
				Hidden   []Case `json:"hidden"`
			} `json:"challenges"`
			Runtime string `json:"image"`
		}
		file, err := files.Open(path)
		if err != nil {
			return nil, err
		}
		decoder := json.NewDecoder(file)
		decoder.DisallowUnknownFields()
		err = decoder.Decode(&manifest)
		if err == nil && decoder.Decode(new(any)) != io.EOF {
			err = fmt.Errorf("unexpected content after manifest")
		}
		file.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		track := manifest.Track
		track.Image = manifest.Runtime
		if manifest.Version != 1 || !slug.MatchString(track.ID) || track.ID != filepath.Base(filepath.Dir(path)) ||
			!image.MatchString(track.Image) || track.Title == "" || track.Language == "" || track.Filename == "" ||
			(track.Kind != "language" && track.Kind != "database") || len(manifest.Entries) == 0 {
			return nil, fmt.Errorf("%s: invalid track metadata", path)
		}
		ids := map[string]bool{}
		for _, entry := range manifest.Entries {
			challenge := entry.Challenge
			if !slug.MatchString(challenge.ID) || ids[challenge.ID] || !slices.Contains(Levels, challenge.Level) ||
				challenge.Title == "" || challenge.Concept == "" || challenge.Description == "" || len(challenge.Starter) > MaxSource ||
				len(challenge.Examples) == 0 || len(entry.Public) < 1 || len(entry.Hidden) < 1 || len(entry.Public)+len(entry.Hidden) > 4 {
				return nil, fmt.Errorf("%s: invalid challenge %q", path, challenge.ID)
			}
			ids[challenge.ID] = true
			for _, cases := range [][]Case{entry.Public, entry.Hidden} {
				for i := range cases {
					if err := loadSetup(files, track.ID, &cases[i]); err != nil {
						return nil, fmt.Errorf("%s: challenge %q: %w", path, challenge.ID, err)
					}
				}
			}
			challenge.Settings, challenge.Public, challenge.Hidden = entry.Settings, entry.Public, entry.Hidden
			track.Challenges = append(track.Challenges, challenge)
		}
		result.Tracks = append(result.Tracks, track)
	}
	return result, nil
}

func loadSetup(files fs.FS, track string, sample *Case) error {
	if sample.SetupFile == "" {
		return nil
	}
	if sample.Setup != "" || sample.SetupFile == "." || !fs.ValidPath(sample.SetupFile) {
		return fmt.Errorf("invalid setup_file %q", sample.SetupFile)
	}
	data, err := fs.ReadFile(files, track+"/"+sample.SetupFile)
	if err != nil {
		return err
	}
	source := string(data)
	if len(source) == 0 || len(source) > 64*1024 || strings.IndexByte(source, 0) >= 0 {
		return fmt.Errorf("invalid setup file content in %q", sample.SetupFile)
	}
	sample.Setup = source
	return nil
}

func (c *Catalog) Find(trackID, challengeID string) (*Track, *Challenge) {
	for i := range c.Tracks {
		track := &c.Tracks[i]
		if track.ID == trackID {
			for j := range track.Challenges {
				challenge := &track.Challenges[j]
				if challenge.ID == challengeID {
					return track, challenge
				}
			}
		}
	}
	return nil, nil
}
