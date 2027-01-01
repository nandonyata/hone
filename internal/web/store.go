package web

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

//go:embed schema.sql
var schema string

const sessionAge = 30 * 24 * time.Hour

var (
	errCredentials = errors.New("invalid email or password")
	errEmailTaken  = errors.New("email is already registered")
)

type User struct {
	ID    int64  `json:"-"`
	Email string `json:"email"`
}

type Progress struct {
	Track     string `json:"track"`
	Challenge string `json:"challenge"`
	Solved    bool   `json:"solved"`
	Attempts  int    `json:"attempts"`
	Source    string `json:"source,omitempty"`
}

type Store struct {
	DB        *sql.DB
	dummyHash []byte
}

func NewStore(ctx context.Context, db *sql.DB) (*Store, error) {
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return nil, err
	}
	dummy, err := bcrypt.GenerateFromPassword([]byte("unused dummy password"), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return &Store{DB: db, dummyHash: dummy}, nil
}

func (s *Store) register(ctx context.Context, email, password string) (User, string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, "", err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return User{}, "", err
	}
	defer tx.Rollback()
	user := User{Email: email}
	err = tx.QueryRowContext(ctx, "INSERT INTO users (email,password_hash) VALUES ($1,$2) RETURNING id", email, hash).Scan(&user.ID)
	if err != nil {
		var postgres *pgconn.PgError
		if errors.As(err, &postgres) && postgres.Code == "23505" {
			return User{}, "", errEmailTaken
		}
		return User{}, "", err
	}
	token, err := newSession(ctx, tx, user.ID)
	if err != nil {
		return User{}, "", err
	}
	return user, token, tx.Commit()
}

func (s *Store) login(ctx context.Context, email, password string) (User, string, error) {
	user := User{Email: email}
	hash := s.dummyHash
	err := s.DB.QueryRowContext(ctx, "SELECT id,password_hash FROM users WHERE email=$1", email).Scan(&user.ID, &hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return User{}, "", err
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || err != nil {
		return User{}, "", errCredentials
	}
	token, err := newSession(ctx, s.DB, user.ID)
	return user, token, err
}

type execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func newSession(ctx context.Context, db execer, userID int64) (string, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(random[:])
	if _, err := db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= now()"); err != nil {
		return "", err
	}
	_, err := db.ExecContext(ctx, "INSERT INTO sessions (token_hash,user_id,expires_at) VALUES ($1,$2,$3)",
		tokenHash(token), userID, time.Now().Add(sessionAge))
	return token, err
}

func tokenHash(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

func (s *Store) user(ctx context.Context, token string) (User, error) {
	var user User
	err := s.DB.QueryRowContext(ctx, `SELECT u.id,u.email FROM users u JOIN sessions s ON u.id=s.user_id
		WHERE s.token_hash=$1 AND s.expires_at > now()`, tokenHash(token)).Scan(&user.ID, &user.Email)
	return user, err
}

func (s *Store) logout(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash=$1", tokenHash(token))
	return err
}

func (s *Store) record(ctx context.Context, userID int64, track, challenge, source string, passed bool) (Progress, error) {
	p := Progress{Track: track, Challenge: challenge, Source: source}
	err := s.DB.QueryRowContext(ctx, `INSERT INTO progress (user_id,track,challenge,source,solved,attempts)
		VALUES ($1,$2,$3,$4,$5,1) ON CONFLICT (user_id,track,challenge) DO UPDATE
		SET solved=progress.solved OR excluded.solved, attempts=progress.attempts+1, source=excluded.source
		RETURNING solved,attempts`, userID, track, challenge, source, passed).Scan(&p.Solved, &p.Attempts)
	return p, err
}

func (s *Store) progress(ctx context.Context, userID int64) ([]Progress, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT track,challenge,solved,attempts,source FROM progress WHERE user_id=$1", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Progress{}
	for rows.Next() {
		var p Progress
		if err := rows.Scan(&p.Track, &p.Challenge, &p.Solved, &p.Attempts, &p.Source); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}
