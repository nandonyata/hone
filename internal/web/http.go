package web

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"hone/internal/catalog"
	"hone/internal/runner"
)

const sessionName = "hone_session"

type API struct {
	Catalog      *catalog.Catalog
	Store        *Store
	Judge        runner.Judge
	SecureCookie bool
	Static       string
}

func (a API) Handler() http.Handler {
	mux := http.NewServeMux()
	all := limiter{limit: 180, interval: time.Minute}
	auth := limiter{limit: 10, interval: time.Minute}
	execution := limiter{limit: 12, interval: time.Minute}
	byUser := limiter{limit: 12, interval: time.Minute}
	slots := make(chan struct{}, 2)
	authSlots := make(chan struct{}, 4)

	mux.HandleFunc("GET /api/catalog", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"levels": catalog.Levels, "tracks": a.Catalog.Tracks})
	})
	mux.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		user, err := a.currentUser(r)
		if err == nil || errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusOK, map[string]any{"user": user})
			return
		}
		internalError(w, err)
	})
	for _, action := range []string{"register", "login"} {
		mux.HandleFunc("POST /api/"+action, func(w http.ResponseWriter, r *http.Request) {
			if !auth.allow(address(r)) {
				rateError(w)
				return
			}
			select {
			case authSlots <- struct{}{}:
				defer func() { <-authSlots }()
			default:
				rateError(w)
				return
			}
			a.authenticate(w, r, action == "register")
		})
	}
	mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		if !readJSON(w, r, &struct{}{}) {
			return
		}
		if cookie, err := r.Cookie(sessionName); err == nil {
			if err := a.Store.logout(r.Context(), cookie.Value); err != nil {
				internalError(w, err)
				return
			}
		}
		a.sessionCookie(w, "", -1)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/progress", func(w http.ResponseWriter, r *http.Request) {
		user, err := a.currentUser(r)
		if err != nil {
			userError(w, err)
			return
		}
		data, err := a.Store.progress(r.Context(), user.ID)
		if err != nil {
			internalError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, data)
	})
	for _, action := range []string{"run", "submit"} {
		mux.HandleFunc("POST /api/"+action, func(w http.ResponseWriter, r *http.Request) {
			if !execution.allow(address(r)) {
				rateError(w)
				return
			}
			user, err := a.currentUser(r)
			if err != nil && (action == "submit" || !errors.Is(err, sql.ErrNoRows)) {
				userError(w, err)
				return
			}
			if user != nil && !byUser.allow(strconv.FormatInt(user.ID, 10)) {
				rateError(w)
				return
			}
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			default:
				writeError(w, http.StatusTooManyRequests, "The runner is busy. Try again in a moment.")
				return
			}
			a.execute(w, r, user, action == "submit")
		})
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "Endpoint not found.")
	})
	if a.Static != "" {
		static := http.FileServer(http.Dir(a.Static))
		mux.Handle("GET /assets/", static)
		mux.Handle("GET /favicon.svg", static)
		spa := func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, a.Static+string(os.PathSeparator)+"index.html")
		}
		mux.HandleFunc("GET /{$}", spa)
		mux.HandleFunc("GET /practice/", spa)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
			if !all.allow(address(r)) {
				rateError(w)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func (a API) authenticate(w http.ResponseWriter, r *http.Request, register bool) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	parsed, parseErr := mail.ParseAddress(email)
	if len(email) > 254 || parseErr != nil || parsed.Address != email {
		writeError(w, http.StatusBadRequest, "Enter a valid email address.")
		return
	}
	if len(input.Password) == 0 || len(input.Password) > 72 || (register && len(input.Password) < 8) {
		writeError(w, http.StatusBadRequest, "Use a password between 8 and 72 bytes.")
		return
	}
	var user User
	var token string
	var err error
	status := http.StatusOK
	if register {
		user, token, err = a.Store.register(r.Context(), email, input.Password)
		status = http.StatusCreated
	} else {
		user, token, err = a.Store.login(r.Context(), email, input.Password)
	}
	switch {
	case errors.Is(err, errCredentials):
		writeError(w, http.StatusUnauthorized, "Invalid email or password.")
	case errors.Is(err, errEmailTaken):
		writeError(w, http.StatusConflict, "This email is already registered.")
	case err != nil:
		internalError(w, err)
	default:
		a.sessionCookie(w, token, int(sessionAge.Seconds()))
		writeJSON(w, status, user)
	}
}

func (a API) sessionCookie(w http.ResponseWriter, token string, age int) {
	http.SetCookie(w, &http.Cookie{Name: sessionName, Value: token, Path: "/", MaxAge: age,
		HttpOnly: true, Secure: a.SecureCookie, SameSite: http.SameSiteStrictMode})
}

func (a API) currentUser(r *http.Request) (*User, error) {
	cookie, err := r.Cookie(sessionName)
	if err != nil || len(cookie.Value) != 43 {
		return nil, sql.ErrNoRows
	}
	user, err := a.Store.user(r.Context(), cookie.Value)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (a API) execute(w http.ResponseWriter, r *http.Request, user *User, submit bool) {
	var input struct {
		Track     string `json:"track"`
		Challenge string `json:"challenge"`
		Source    string `json:"source"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if track, _ := a.Catalog.Find(input.Track, input.Challenge); track == nil {
		writeError(w, http.StatusNotFound, "Challenge not found.")
		return
	}
	if strings.TrimSpace(input.Source) == "" || len(input.Source) > catalog.MaxSource || strings.ContainsRune(input.Source, 0) {
		writeError(w, http.StatusBadRequest, "Enter a solution under 32 KiB.")
		return
	}
	result, err := a.Judge.Grade(r.Context(), runner.Job{Track: input.Track, Challenge: input.Challenge, Source: input.Source, Submit: submit})
	if errors.Is(err, runner.ErrBusy) {
		writeError(w, http.StatusTooManyRequests, "The runner is busy. Try again in a moment.")
		return
	}
	if err != nil {
		log.Printf("runner request: %v", err)
		writeError(w, http.StatusServiceUnavailable, "The runner is temporarily unavailable.")
		return
	}
	response := struct {
		runner.Result
		Progress *Progress `json:"progress,omitempty"`
	}{Result: result}
	if submit {
		p, err := a.Store.record(r.Context(), user.ID, input.Track, input.Challenge, input.Source, result.Passed)
		if err != nil {
			internalError(w, err)
			return
		}
		response.Progress = &p
	}
	writeJSON(w, http.StatusOK, response)
}

func userError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, "Sign in to save a submission.")
		return
	}
	internalError(w, err)
}

func readJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Send application/json.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, runner.MaxRequest)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return false
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func internalError(w http.ResponseWriter, err error) {
	log.Printf("API error: %v", err)
	writeError(w, http.StatusInternalServerError, "Something went wrong. Try again.")
}

func address(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func rateError(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "60")
	writeError(w, http.StatusTooManyRequests, "Too many requests. Try again in a minute.")
}

type window struct {
	count int
	until time.Time
}

type limiter struct {
	mutex    sync.Mutex
	windows  map[string]window
	sweep    time.Time
	interval time.Duration
	limit    int
}

func (l *limiter) allow(key string) bool {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	now := time.Now()
	if l.windows == nil {
		l.windows = make(map[string]window)
	}
	if !now.Before(l.sweep) {
		for k, entry := range l.windows {
			if !now.Before(entry.until) {
				delete(l.windows, k)
			}
		}
		l.sweep = now.Add(l.interval)
	}
	entry, exists := l.windows[key]
	if !exists && len(l.windows) >= 10000 {
		return false
	}
	if !now.Before(entry.until) {
		entry = window{until: now.Add(l.interval)}
	}
	if entry.count >= l.limit {
		return false
	}
	entry.count++
	l.windows[key] = entry
	return true
}
