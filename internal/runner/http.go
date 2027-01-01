package runner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"hone/internal/catalog"
)

const MaxRequest = 256 * 1024

func Worker(judge Judge, token string, c *catalog.Catalog) http.Handler {
	key := sha256.Sum256([]byte("Bearer " + token))
	mux := http.NewServeMux()
	mux.HandleFunc("POST /grade", func(w http.ResponseWriter, r *http.Request) {
		provided := sha256.Sum256([]byte(r.Header.Get(TokenHeader)))
		if subtle.ConstantTimeCompare(provided[:], key[:]) != 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, MaxRequest)
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		var job Job
		if dec.Decode(&job) != nil || dec.Decode(new(any)) != io.EOF || len(job.Source) > catalog.MaxSource {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if track, _ := c.Find(job.Track, job.Challenge); track == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), JobTimeout)
		defer cancel()
		result, err := judge.Grade(ctx, job)
		if errors.Is(err, ErrBusy) {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	})
	return mux
}

type Client struct {
	URL   string
	Token string
	HTTP  *http.Client
}

func (c Client) Grade(ctx context.Context, job Job) (Result, error) {
	body, err := json.Marshal(job)
	if err != nil {
		return Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/grade", bytes.NewReader(body))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set(TokenHeader, "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return Result{}, ErrBusy
	}
	if resp.StatusCode != http.StatusOK {
		return Result{}, ErrUnavailable
	}
	var result Result
	err = json.NewDecoder(io.LimitReader(resp.Body, MaxRequest)).Decode(&result)
	if err != nil || len(result.Checks) == 0 {
		return Result{}, ErrUnavailable
	}
	return result, nil
}
