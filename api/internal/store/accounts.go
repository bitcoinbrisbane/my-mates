package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	// SignInLasts is how long a member stays signed in.
	SignInLasts = 30 * 24 * time.Hour
	// ChallengeLasts is how long someone has to finish with Face ID.
	ChallengeLasts = 5 * time.Minute
)

type Account struct {
	ID, Name string
	Admin    bool
}

type ChallengeKind string

const (
	CreatePasskey ChallengeKind = "CREATE"
	SignIn        ChallengeKind = "SIGN_IN"
)

// SaveChallenge keeps data until TakeChallenge asks for it, and clears out old ones.
func (s *Store) SaveChallenge(ctx context.Context, kind ChallengeKind, data []byte) (id string, err error) {
	now := s.now()
	if _, err := s.db.Exec(ctx, `DELETE FROM passkey_challenges WHERE expires_at <= $1`, now); err != nil {
		return "", err
	}
	err = s.db.QueryRow(ctx, `INSERT INTO passkey_challenges (kind, data, expires_at) VALUES ($1, $2, $3) RETURNING id`,
		kind, string(data), now.Add(ChallengeLasts)).Scan(&id)
	return id, err
}

// TakeChallenge returns a challenge and deletes it, so it can't be used again.
func (s *Store) TakeChallenge(ctx context.Context, kind ChallengeKind, id string) ([]byte, error) {
	var data string
	err := s.db.QueryRow(ctx, `DELETE FROM passkey_challenges WHERE id = $1 AND kind = $2 AND expires_at > $3 RETURNING data::text`,
		id, kind, s.now()).Scan(&data)
	return []byte(data), found(err)
}

// CreateAccount adds an account with its first passkey and signs it in.
func (s *Store) CreateAccount(ctx context.Context, a Account, passkeyID, passkey []byte) (token string, expires time.Time, err error) {
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		now := s.now()
		if _, err := tx.Exec(ctx, `INSERT INTO accounts (id, name, created_at) VALUES ($1, $2, $3)`, a.ID, a.Name, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO passkeys (id, account_id, data, created_at, last_used_at) VALUES ($1, $2, $3, $4, $4)`,
			passkeyID, a.ID, string(passkey), now); err != nil {
			return err
		}
		token, expires, err = s.signIn(ctx, tx, a.ID)
		return err
	})
	return token, expires, err
}

// Passkey returns a passkey's data and the account it belongs to.
func (s *Store) Passkey(ctx context.Context, passkeyID []byte) (a Account, data []byte, err error) {
	var text string
	err = s.db.QueryRow(ctx, `SELECT a.id, a.name, a.admin, p.data::text FROM passkeys p JOIN accounts a ON a.id = p.account_id WHERE p.id = $1`,
		passkeyID).Scan(&a.ID, &a.Name, &a.Admin, &text)
	return a, []byte(text), found(err)
}

// UsePasskey saves a passkey's new data after a sign-in and starts that sign-in.
func (s *Store) UsePasskey(ctx context.Context, accountID string, passkeyID, passkey []byte) (token string, expires time.Time, err error) {
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE passkeys SET data = $3, last_used_at = $4 WHERE id = $1 AND account_id = $2`,
			passkeyID, accountID, string(passkey), s.now())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		token, expires, err = s.signIn(ctx, tx, accountID)
		return err
	})
	return token, expires, err
}

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func (s *Store) signIn(ctx context.Context, db execer, accountID string) (string, time.Time, error) {
	token, now := rand.Text(), s.now()
	expires := now.Add(SignInLasts)
	if _, err := db.Exec(ctx, `DELETE FROM sign_ins WHERE account_id = $1 AND expires_at <= $2`, accountID, now); err != nil {
		return "", time.Time{}, err
	}
	_, err := db.Exec(ctx, `INSERT INTO sign_ins (token_hash, account_id, created_at, expires_at) VALUES ($1, $2, $3, $4)`,
		hash(token), accountID, now, expires)
	return token, expires, err
}

// SignedIn returns the account a token belongs to, or ErrNotFound.
func (s *Store) SignedIn(ctx context.Context, token string) (a Account, err error) {
	err = s.db.QueryRow(ctx, `SELECT a.id, a.name, a.admin FROM sign_ins s JOIN accounts a ON a.id = s.account_id WHERE s.token_hash = $1 AND s.expires_at > $2`,
		hash(token), s.now()).Scan(&a.ID, &a.Name, &a.Admin)
	return a, found(err)
}

func (s *Store) SignOut(ctx context.Context, token string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM sign_ins WHERE token_hash = $1`, hash(token))
	return err
}

func hash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
