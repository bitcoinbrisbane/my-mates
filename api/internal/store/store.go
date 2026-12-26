// Package store keeps members, parking sessions and claims in Postgres.
package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bitcoinbrisbane/my-mates/api/internal/cover"
	"github.com/bitcoinbrisbane/my-mates/api/internal/usererr"
)

const (
	ErrNotFound      = usererr.Error("not found")
	ErrAlreadyParked = usererr.Error("you already have a parking session running")
	ErrNoParksLeft   = usererr.Error("no parks left this month")
	ErrNoClaimsLeft  = usererr.Error("no claims left this year")
	ErrNotCovered    = usererr.Error("your cover doesn't include that")
	ErrOutsidePark   = usererr.Error("that happened outside this parking session")
	ErrBadTimes      = usererr.Error("the time to move by must be in the future")
	ErrBadAmount     = usererr.Error("the amount must be more than zero")
	ErrBadLocation   = usererr.Error("a location is needed")
	ErrDecided       = usererr.Error("that claim has already been decided")
	ErrAlreadyMember = usererr.Error("you have already signed up")
	ErrBadName       = usererr.Error("a name of up to 100 characters is needed")
	ErrBadPlate      = usererr.Error("a number plate has 1 to 9 letters and numbers")
	ErrBadState      = usererr.Error("no state or territory with that name")
)

// State is the Australian state or territory that issued a number plate.
type State string

var States = []State{"ACT", "NSW", "NT", "QLD", "SA", "TAS", "VIC", "WA"}

type Member struct {
	ID, Name, Plate string
	State           State
	Size            cover.Size
	ParksPerMonth   int
}

// Session is one park. Plate, State and Size are the member's car and cover
// when it started, whatever they have changed to since.
type Session struct {
	ID, MemberID, Location string
	StartedAt, MoveBy      time.Time
	EndedAt                *time.Time
	Plate                  string
	State                  State
	Size                   cover.Size
}

type ClaimStatus string

const (
	Pending  ClaimStatus = "PENDING"
	Approved ClaimStatus = "APPROVED"
	Declined ClaimStatus = "DECLINED"
)

type Claim struct {
	ID, MemberID, SessionID string
	Kind                    cover.Kind
	AmountCents             int
	PayableCents            int // AmountCents, capped at the plan's limit
	HappenedAt, CreatedAt   time.Time
	Status                  ClaimStatus
	DecidedAt               *time.Time
	Plate                   string // the car that was parked
	State                   State
}

const (
	memberCols  = `id, name, plate, state, size, parks_per_month`
	sessionCols = `id, member_id, location, started_at, move_by, ended_at, plate, state, size`
	claimCols   = `c.id, c.member_id, c.session_id, c.kind, c.amount_cents, c.payable_cents, c.happened_at, c.created_at, c.status, c.decided_at, p.plate, p.state`
	// claimJoin follows "FROM claims", or the name of a query that returns claims rows.
	claimJoin = ` c JOIN parking_sessions p ON p.id = c.session_id`
)

func scanMember(r pgx.Row) (m Member, err error) {
	err = r.Scan(&m.ID, &m.Name, &m.Plate, &m.State, &m.Size, &m.ParksPerMonth)
	return m, found(err)
}

func scanSession(r pgx.Row) (s Session, err error) {
	err = r.Scan(&s.ID, &s.MemberID, &s.Location, &s.StartedAt, &s.MoveBy, &s.EndedAt, &s.Plate, &s.State, &s.Size)
	return s, found(err)
}

func scanClaim(r pgx.Row) (c Claim, err error) {
	err = r.Scan(&c.ID, &c.MemberID, &c.SessionID, &c.Kind, &c.AmountCents, &c.PayableCents, &c.HappenedAt, &c.CreatedAt, &c.Status, &c.DecidedAt, &c.Plate, &c.State)
	return c, found(err)
}

func found(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

type Store struct {
	db   *pgxpool.Pool
	now  func() time.Time
	zone *time.Location
}

// Open connects to the database and brings its tables up to date.
// Parks reset at the start of each month in zone.
func Open(ctx context.Context, url string, now func() time.Time, zone *time.Location) (*Store, error) {
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	// Postgres keeps microseconds, so compare times at that precision.
	s := &Store{db: db, now: func() time.Time { return now().Truncate(time.Microsecond) }, zone: zone}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() { s.db.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.db.Ping(ctx) }

// PutMember adds a member, or replaces the one with that ID. It is for seeding
// and checks nothing: people join with SignUp.
func (s *Store) PutMember(ctx context.Context, m Member) error {
	_, err := s.db.Exec(ctx, `INSERT INTO members (`+memberCols+`) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, plate = excluded.plate, state = excluded.state,
			size = excluded.size, parks_per_month = excluded.parks_per_month`,
		m.ID, m.Name, m.Plate, m.State, m.Size, m.ParksPerMonth)
	return err
}

// cleanPlate returns a plate in capitals with single spaces, as "482 MTE".
func cleanPlate(plate string, state State) (string, error) {
	if !slices.Contains(States, state) {
		return "", ErrBadState
	}
	plate = strings.ToUpper(strings.Join(strings.Fields(plate), " "))
	n := 0
	for _, r := range plate {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			n++
		case r != ' ':
			return "", ErrBadPlate
		}
	}
	if n < 1 || n > 9 {
		return "", ErrBadPlate
	}
	return plate, nil
}

func checkCover(size cover.Size, parksPerMonth int) error {
	plan, err := cover.Find(size)
	if err != nil {
		return err
	}
	_, err = plan.Price(parksPerMonth)
	return err
}

// SignUp makes the person with m.ID a member. They can do it once.
func (s *Store) SignUp(ctx context.Context, m Member) (Member, error) {
	m.Name = strings.Join(strings.Fields(m.Name), " ")
	if m.Name == "" || utf8.RuneCountInString(m.Name) > 100 {
		return Member{}, ErrBadName
	}
	var err error
	if m.Plate, err = cleanPlate(m.Plate, m.State); err != nil {
		return Member{}, err
	}
	if err := checkCover(m.Size, m.ParksPerMonth); err != nil {
		return Member{}, err
	}
	out, err := scanMember(s.db.QueryRow(ctx, `INSERT INTO members (`+memberCols+`) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (id) DO NOTHING RETURNING `+memberCols, m.ID, m.Name, m.Plate, m.State, m.Size, m.ParksPerMonth))
	if errors.Is(err, ErrNotFound) {
		return Member{}, ErrAlreadyMember
	}
	return out, err
}

// SetCar changes the member's car. A session that is running, and any claim on
// an earlier session, stays with the car that was parked.
func (s *Store) SetCar(ctx context.Context, memberID, plate string, state State) (Member, error) {
	plate, err := cleanPlate(plate, state)
	if err != nil {
		return Member{}, err
	}
	return scanMember(s.db.QueryRow(ctx, `UPDATE members SET plate = $2, state = $3 WHERE id = $1 RETURNING `+memberCols, memberID, plate, state))
}

// ChangeCover changes the member's size and parks a month. The parks allowance
// changes straight away. The size applies to sessions started from now on: a
// claim uses the size its session started with, so nobody can upgrade after a fine.
func (s *Store) ChangeCover(ctx context.Context, memberID string, size cover.Size, parksPerMonth int) (Member, error) {
	if err := checkCover(size, parksPerMonth); err != nil {
		return Member{}, err
	}
	return scanMember(s.db.QueryRow(ctx, `UPDATE members SET size = $2, parks_per_month = $3 WHERE id = $1 RETURNING `+memberCols, memberID, size, parksPerMonth))
}

func (s *Store) Member(ctx context.Context, id string) (Member, error) {
	return scanMember(s.db.QueryRow(ctx, `SELECT `+memberCols+` FROM members WHERE id = $1`, id))
}

// withMember runs fn in a transaction that holds the member's row, so that two
// requests from one member can't both use the last park or claim.
func (s *Store) withMember(ctx context.Context, id string, fn func(pgx.Tx, Member) error) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		m, err := scanMember(tx.QueryRow(ctx, `SELECT `+memberCols+` FROM members WHERE id = $1 FOR UPDATE`, id))
		if err != nil {
			return err
		}
		return fn(tx, m)
	})
}

// querier is the pool or a transaction.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *Store) parksUsed(ctx context.Context, q querier, memberID string) (n int, err error) {
	t := s.now().In(s.zone)
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, s.zone)
	err = q.QueryRow(ctx, `SELECT count(*) FROM parking_sessions WHERE member_id = $1 AND started_at >= $2`, memberID, start).Scan(&n)
	return n, err
}

func (s *Store) claimsUsed(ctx context.Context, q querier, memberID string) (n int, err error) {
	err = q.QueryRow(ctx, `SELECT count(*) FROM claims WHERE member_id = $1 AND status <> 'DECLINED' AND created_at > $2`,
		memberID, s.now().AddDate(-1, 0, 0)).Scan(&n)
	return n, err
}

// ParksUsed counts sessions started this calendar month.
func (s *Store) ParksUsed(ctx context.Context, memberID string) (int, error) {
	return s.parksUsed(ctx, s.db, memberID)
}

// ClaimsUsed counts claims in the last 12 months. Declined claims don't count.
func (s *Store) ClaimsUsed(ctx context.Context, memberID string) (int, error) {
	return s.claimsUsed(ctx, s.db, memberID)
}

func active(ctx context.Context, q querier, memberID string) (*Session, error) {
	x, err := scanSession(q.QueryRow(ctx, `SELECT `+sessionCols+` FROM parking_sessions WHERE member_id = $1 AND ended_at IS NULL`, memberID))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &x, nil
}

// Active returns the member's running session, or nil.
func (s *Store) Active(ctx context.Context, memberID string) (*Session, error) {
	return active(ctx, s.db, memberID)
}

func (s *Store) StartParking(ctx context.Context, memberID, location string, moveBy time.Time) (out Session, err error) {
	location = strings.TrimSpace(location)
	if location == "" {
		return out, ErrBadLocation
	}
	err = s.withMember(ctx, memberID, func(tx pgx.Tx, m Member) error {
		now := s.now()
		moveBy := moveBy.Truncate(time.Microsecond)
		if !moveBy.After(now) {
			return ErrBadTimes
		}
		running, err := active(ctx, tx, m.ID)
		if err != nil {
			return err
		}
		if running != nil {
			return ErrAlreadyParked
		}
		used, err := s.parksUsed(ctx, tx, m.ID)
		if err != nil {
			return err
		}
		if used >= m.ParksPerMonth {
			return ErrNoParksLeft
		}
		out, err = scanSession(tx.QueryRow(ctx, `INSERT INTO parking_sessions (member_id, location, started_at, move_by, plate, state, size)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+sessionCols, m.ID, location, now, moveBy, m.Plate, m.State, m.Size))
		return err
	})
	return out, err
}

func (s *Store) EndParking(ctx context.Context, memberID string) (Session, error) {
	return scanSession(s.db.QueryRow(ctx, `UPDATE parking_sessions SET ended_at = $2
		WHERE member_id = $1 AND ended_at IS NULL RETURNING `+sessionCols, memberID, s.now()))
}

func (s *Store) SubmitClaim(ctx context.Context, memberID, sessionID string, kind cover.Kind, amountCents int, happenedAt time.Time) (out Claim, err error) {
	if amountCents <= 0 {
		return out, ErrBadAmount
	}
	err = s.withMember(ctx, memberID, func(tx pgx.Tx, m Member) error {
		park, err := scanSession(tx.QueryRow(ctx, `SELECT `+sessionCols+` FROM parking_sessions WHERE id = $1 AND member_id = $2`, sessionID, m.ID))
		if err != nil {
			return err
		}
		// The cover the session started with, not the member's cover today.
		plan, err := cover.Find(park.Size)
		if err != nil {
			return err
		}
		if !plan.Includes(kind) {
			return ErrNotCovered
		}
		now := s.now()
		if happenedAt.Before(park.StartedAt) || happenedAt.After(now) || park.EndedAt != nil && happenedAt.After(*park.EndedAt) {
			return ErrOutsidePark
		}
		used, err := s.claimsUsed(ctx, tx, m.ID)
		if err != nil {
			return err
		}
		if used >= cover.ClaimsPerYear {
			return ErrNoClaimsLeft
		}
		out, err = scanClaim(tx.QueryRow(ctx, `WITH made AS (INSERT INTO claims (member_id, session_id, kind, amount_cents, payable_cents, happened_at, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING *) SELECT `+claimCols+` FROM made`+claimJoin,
			m.ID, park.ID, kind, amountCents, min(amountCents, plan.LimitCents), happenedAt, now))
		return err
	})
	return out, err
}

// Claims lists claims, newest first. Empty filters match everything.
func (s *Store) Claims(ctx context.Context, memberID string, status ClaimStatus) ([]Claim, error) {
	rows, err := s.db.Query(ctx, `SELECT `+claimCols+` FROM claims`+claimJoin+`
		WHERE ($1::text = '' OR c.member_id = $1) AND ($2::text = '' OR c.status = $2) ORDER BY c.created_at DESC, c.id`, memberID, string(status))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Claim, error) { return scanClaim(r) })
}

func (s *Store) DecideClaim(ctx context.Context, adminID, claimID string, approve bool) (Claim, error) {
	status := Declined
	if approve {
		status = Approved
	}
	c, err := scanClaim(s.db.QueryRow(ctx, `WITH decided AS (UPDATE claims SET status = $2, decided_by = $3, decided_at = $4
		WHERE id = $1 AND status = 'PENDING' RETURNING *) SELECT `+claimCols+` FROM decided`+claimJoin, claimID, status, adminID, s.now()))
	if !errors.Is(err, ErrNotFound) {
		return c, err
	}
	var exists bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT FROM claims WHERE id = $1)`, claimID).Scan(&exists); err != nil {
		return Claim{}, err
	}
	if exists {
		return Claim{}, ErrDecided
	}
	return Claim{}, ErrNotFound
}
