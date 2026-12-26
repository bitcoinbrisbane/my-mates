package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// User is someone who can sign in. They are known by the rego they signed up
// with, which is also the label on their passkey. It stays the same if they
// change their car later.
type User struct {
	ID, Rego string
	State    State // empty for people who signed up with a name, before regos
	Admin    bool
}

// CleanName tidies a person's name, or returns ErrBadName.
func CleanName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return "", ErrBadName
	}
	return name, nil
}

// SaveCeremony keeps the state of a registration or sign-in that has begun,
// and returns the id to finish it with.
func (s *Store) SaveCeremony(ctx context.Context, data any, ttl time.Duration) (id string, err error) {
	now := s.now()
	if _, err := s.db.Exec(ctx, `DELETE FROM ceremonies WHERE expires_at <= $1`, now); err != nil {
		return "", err
	}
	err = s.db.QueryRow(ctx, `INSERT INTO ceremonies (data, expires_at) VALUES ($1, $2) RETURNING id`, data, now.Add(ttl)).Scan(&id)
	return id, err
}

// TakeCeremony reads a ceremony's state into data and removes it, so that it
// can be finished once. It returns ErrNotFound if it has expired or been used.
func (s *Store) TakeCeremony(ctx context.Context, id string, data any) error {
	var raw []byte
	err := s.db.QueryRow(ctx, `DELETE FROM ceremonies WHERE id = $1 AND expires_at > $2 RETURNING data`, id, s.now()).Scan(&raw)
	if err != nil {
		return found(err)
	}
	return json.Unmarshal(raw, data)
}

// AddUser adds someone with their first passkey.
func (s *Store) AddUser(ctx context.Context, id, rego string, state State, credentialID []byte, credential any) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		now := s.now()
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, name, plate_state, created_at) VALUES ($1, $2, $3, $4)`, id, rego, state, now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO passkeys (id, user_id, credential, created_at) VALUES ($1, $2, $3, $4)`, credentialID, id, credential, now)
		return err
	})
}

// UserPasskeys returns someone and their passkeys, each as it was stored.
func (s *Store) UserPasskeys(ctx context.Context, userID string) (u User, credentials []json.RawMessage, err error) {
	if u, err = s.User(ctx, userID); err != nil {
		return u, nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT credential FROM passkeys WHERE user_id = $1 ORDER BY created_at`, userID)
	if err != nil {
		return u, nil, err
	}
	credentials, err = pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
	return u, credentials, err
}

// UsedPasskey stores a passkey again after a sign-in, which moves its counter.
func (s *Store) UsedPasskey(ctx context.Context, credentialID []byte, credential any) error {
	_, err := s.db.Exec(ctx, `UPDATE passkeys SET credential = $2, last_used_at = $3 WHERE id = $1`, credentialID, credential, s.now())
	return err
}

// User returns someone who has signed up with a passkey.
func (s *Store) User(ctx context.Context, id string) (u User, err error) {
	err = s.db.QueryRow(ctx, `SELECT id, name, coalesce(plate_state, ''), EXISTS (SELECT FROM admins WHERE user_id = users.id) FROM users WHERE id = $1`, id).Scan(&u.ID, &u.Rego, &u.State, &u.Admin)
	return u, found(err)
}

// MakeAdmin is for tests and for doing by hand. Nothing a visitor can reach calls it.
func (s *Store) MakeAdmin(ctx context.Context, userID string) error {
	_, err := s.db.Exec(ctx, `INSERT INTO admins (user_id) VALUES ($1) ON CONFLICT DO NOTHING`, userID)
	return err
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// NewSession signs someone in for ttl and returns the token to give them.
// Only its hash is kept, so the database can't be used to sign in as anyone.
func (s *Store) NewSession(ctx context.Context, userID string, ttl time.Duration) (token string, expires time.Time, err error) {
	token = rand.Text() + rand.Text()
	now := s.now()
	expires = now.Add(ttl)
	_, err = s.db.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES ($1, $2, $3, $4)`, hashToken(token), userID, now, expires)
	return token, expires, err
}

// SessionUser returns who a token belongs to, or ErrNotFound if it is unknown,
// expired or revoked.
func (s *Store) SessionUser(ctx context.Context, token string) (User, error) {
	var id string
	err := s.db.QueryRow(ctx, `SELECT user_id FROM sessions WHERE token_hash = $1 AND expires_at > $2 AND revoked_at IS NULL`, hashToken(token), s.now()).Scan(&id)
	if err != nil {
		return User{}, found(err)
	}
	return s.User(ctx, id)
}

// EndSession revokes a token. Revoking one that isn't there is not an error.
func (s *Store) EndSession(ctx context.Context, token string) error {
	_, err := s.db.Exec(ctx, `UPDATE sessions SET revoked_at = $2 WHERE token_hash = $1 AND revoked_at IS NULL`, hashToken(token), s.now())
	return err
}

// EndSessions revokes every session someone has, on every device.
func (s *Store) EndSessions(ctx context.Context, userID string) error {
	_, err := s.db.Exec(ctx, `UPDATE sessions SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, userID, s.now())
	return err
}
