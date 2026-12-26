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
	"github.com/jackc/pgx/v5/pgconn"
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
	ErrNeedsReason   = usererr.Error("say why the claim is declined, for the member to read")
	ErrBadReference  = usererr.Error("the number on the fine or receipt is needed: 4 to 32 letters and numbers")
	ErrClaimedBefore = usererr.Error("that fine has already been claimed")
	ErrNotApproved   = usererr.Error("only an approved claim can be paid")
	ErrAlreadyPaid   = usererr.Error("that claim has already been paid")
	ErrBadReceipt    = usererr.Error("the receipt number from the council or yard is needed")
	ErrBadPaidOn     = usererr.Error("the payment date can't be in the future")
	ErrBadIssuer     = usererr.Error("say who issued the fine, in 2 to 100 characters")
	ErrBadDueDate    = usererr.Error("the due date can't be before the fine")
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
	Reference               *string // the number on the fine or receipt; nil on old claims
	DeclineReason           *string
	Issuer                  *string    // the council or towing yard to pay; nil on old claims
	DueOn                   *time.Time // the day the fine is due, at midnight UTC; nil on old claims
	// The payment to the issuer. All nil until it is made.
	PaidAt        *time.Time // when it was written down
	PaidOn        *time.Time // the day it was made, at midnight UTC
	PaidCents     *int
	ReceiptNumber *string
}

// NewClaim is what a member sends in. Mates Parking pays Issuer, not the member.
type NewClaim struct {
	SessionID   string
	Kind        cover.Kind
	AmountCents int
	HappenedAt  time.Time
	Issuer      string    // the council or towing yard
	Reference   string    // the number on the fine or receipt
	DueOn       time.Time // only the date is used
}

type EventKind string

const (
	Submitted    EventKind = "SUBMITTED"
	ApprovedThen EventKind = "APPROVED"
	DeclinedThen EventKind = "DECLINED"
	Paid         EventKind = "PAID"
)

// ClaimEvent is one thing that happened to a claim. By is a member or an admin.
type ClaimEvent struct {
	Kind EventKind
	By   string
	At   time.Time
	Note string // the reason for a decision, or the receipt number of a payment
}

const (
	memberCols  = `id, name, plate, state, size, parks_per_month`
	sessionCols = `id, member_id, location, started_at, move_by, ended_at, plate, state, size`
	claimCols   = `c.id, c.member_id, c.session_id, c.kind, c.amount_cents, c.payable_cents, c.happened_at, c.created_at, c.status, c.decided_at, p.plate, p.state, c.reference, c.decline_reason, c.issuer, c.due_on, c.paid_at, c.paid_on, c.paid_cents, c.receipt_number`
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
	err = r.Scan(&c.ID, &c.MemberID, &c.SessionID, &c.Kind, &c.AmountCents, &c.PayableCents, &c.HappenedAt, &c.CreatedAt, &c.Status, &c.DecidedAt, &c.Plate, &c.State, &c.Reference, &c.DeclineReason,
		&c.Issuer, &c.DueOn, &c.PaidAt, &c.PaidOn, &c.PaidCents, &c.ReceiptNumber)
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

// CleanPlate returns a plate in capitals with single spaces, as "482 MTE".
func CleanPlate(plate string, state State) (string, error) {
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
	var err error
	if m.Name, err = CleanName(m.Name); err != nil {
		return Member{}, err
	}
	if m.Plate, err = CleanPlate(m.Plate, m.State); err != nil {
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
	plate, err := CleanPlate(plate, state)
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

func addEvent(ctx context.Context, tx pgx.Tx, claimID string, kind EventKind, by string, at time.Time, note string) error {
	_, err := tx.Exec(ctx, `INSERT INTO claim_events (claim_id, kind, by, at, note) VALUES ($1, $2, $3, $4, $5)`, claimID, kind, by, at, note)
	return err
}

// cleanReference keeps the letters and numbers of a fine's number, in capitals,
// so that spaces and dashes don't make one fine look like two.
func cleanReference(ref string) (string, error) {
	var b strings.Builder
	for _, r := range strings.ToUpper(ref) {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	if b.Len() < 4 || b.Len() > 32 {
		return "", ErrBadReference
	}
	return b.String(), nil
}

// day drops the time from t, keeping its date as midnight UTC, which is how
// Postgres dates come back.
func day(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// today is the date in the store's zone.
func (s *Store) today() time.Time { return day(s.now().In(s.zone)) }

// DaysUntilDue is how long is left to pay a claim's fine: 0 on the due date,
// negative after it. It is nil when nothing is owed: the claim is paid or
// declined, or has no due date.
func (s *Store) DaysUntilDue(c Claim) *int {
	if c.DueOn == nil || c.PaidAt != nil || c.Status == Declined {
		return nil
	}
	n := int(day(*c.DueOn).Sub(s.today()).Hours() / 24)
	return &n
}

// SubmitClaim takes a claim for a fine or tow. A fine is its issuer and number,
// and can be claimed once, by anyone, unless that claim was declined.
func (s *Store) SubmitClaim(ctx context.Context, memberID string, n NewClaim) (out Claim, err error) {
	sessionID, kind, amountCents, happenedAt := n.SessionID, n.Kind, n.AmountCents, n.HappenedAt
	if amountCents <= 0 {
		return out, ErrBadAmount
	}
	reference, err := cleanReference(n.Reference)
	if err != nil {
		return out, err
	}
	issuer := strings.Join(strings.Fields(n.Issuer), " ")
	if c := utf8.RuneCountInString(issuer); c < 2 || c > 100 {
		return out, ErrBadIssuer
	}
	dueOn := day(n.DueOn)
	if dueOn.Before(day(happenedAt.In(s.zone))) {
		return out, ErrBadDueDate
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
		out, err = scanClaim(tx.QueryRow(ctx, `WITH made AS (INSERT INTO claims (member_id, session_id, kind, amount_cents, payable_cents, happened_at, created_at, reference, issuer, due_on)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING *) SELECT `+claimCols+` FROM made`+claimJoin,
			m.ID, park.ID, kind, amountCents, min(amountCents, plan.LimitCents), happenedAt, now, reference, issuer, dueOn))
		if err != nil {
			return err
		}
		return addEvent(ctx, tx, out.ID, Submitted, m.ID, now, "")
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "one_claim_per_fine" {
		err = ErrClaimedBefore
	}
	return out, err
}

// Claims lists a member's claims, newest first.
func (s *Store) Claims(ctx context.Context, memberID string) ([]Claim, error) {
	return s.claims(ctx, `c.member_id = $1`, `c.created_at DESC, c.id`, memberID)
}

// MaxPage is the most claims Queue returns at once.
const MaxPage = 200

// Queue lists everyone's claims for admins, in the order to deal with them:
// the nearest due date first, with paid claims last. An empty status matches
// all. It skips offset claims and returns up to limit, which is cut to MaxPage.
func (s *Store) Queue(ctx context.Context, status ClaimStatus, limit, offset int) ([]Claim, error) {
	return s.claims(ctx, `($1::text = '' OR c.status = $1)`, `c.paid_at IS NOT NULL, c.due_on NULLS LAST, c.created_at, c.id LIMIT $2 OFFSET $3`,
		string(status), min(max(limit, 0), MaxPage), max(offset, 0))
}

// QueueCount is how many claims Queue has to page through.
func (s *Store) QueueCount(ctx context.Context, status ClaimStatus) (n int, err error) {
	err = s.db.QueryRow(ctx, `SELECT count(*) FROM claims c WHERE ($1::text = '' OR c.status = $1)`, string(status)).Scan(&n)
	return n, err
}

// Claim returns one claim, whoever it belongs to.
func (s *Store) Claim(ctx context.Context, id string) (Claim, error) {
	return scanClaim(s.db.QueryRow(ctx, `SELECT `+claimCols+` FROM claims`+claimJoin+` WHERE c.id = $1`, id))
}

// Session returns one parking session, whoever it belongs to.
func (s *Store) Session(ctx context.Context, id string) (Session, error) {
	return scanSession(s.db.QueryRow(ctx, `SELECT `+sessionCols+` FROM parking_sessions WHERE id = $1`, id))
}

func (s *Store) claims(ctx context.Context, where, order string, args ...any) ([]Claim, error) {
	rows, err := s.db.Query(ctx, `SELECT `+claimCols+` FROM claims`+claimJoin+` WHERE `+where+` ORDER BY `+order, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Claim, error) { return scanClaim(r) })
}

// ClaimHistory lists what has happened to a claim, oldest first.
func (s *Store) ClaimHistory(ctx context.Context, claimID string) ([]ClaimEvent, error) {
	rows, err := s.db.Query(ctx, `SELECT kind, by, at, note FROM claim_events WHERE claim_id = $1 ORDER BY id`, claimID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ClaimEvent])
}

// DecideClaim approves or declines a pending claim. Declining needs a reason,
// which the member sees. A reason for approving is kept in the history only.
func (s *Store) DecideClaim(ctx context.Context, adminID, claimID string, approve bool, reason string) (out Claim, err error) {
	reason = strings.TrimSpace(reason)
	status, kind, shown := Declined, DeclinedThen, &reason
	if approve {
		status, kind, shown = Approved, ApprovedThen, nil
	} else if reason == "" {
		return out, ErrNeedsReason
	}
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		now := s.now()
		out, err = scanClaim(tx.QueryRow(ctx, `WITH decided AS (UPDATE claims SET status = $2, decided_by = $3, decided_at = $4, decline_reason = $5
			WHERE id = $1 AND status = 'PENDING' RETURNING *) SELECT `+claimCols+` FROM decided`+claimJoin, claimID, status, adminID, now, shown))
		if errors.Is(err, ErrNotFound) {
			return s.whyNot(ctx, tx, claimID, ErrDecided)
		}
		if err != nil {
			return err
		}
		return addEvent(ctx, tx, out.ID, kind, adminID, now, reason)
	})
	return out, err
}

// RecordPayment writes down that Mates Parking paid an approved claim's fine
// to its issuer: the day, the amount and the issuer's receipt number. A claim
// is paid once.
func (s *Store) RecordPayment(ctx context.Context, adminID, claimID string, paidOn time.Time, cents int, receiptNumber string) (out Claim, err error) {
	receiptNumber = strings.TrimSpace(receiptNumber)
	if receiptNumber == "" {
		return out, ErrBadReceipt
	}
	if cents <= 0 {
		return out, ErrBadAmount
	}
	paidOn = day(paidOn)
	if paidOn.After(s.today()) {
		return out, ErrBadPaidOn
	}
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		now := s.now()
		out, err = scanClaim(tx.QueryRow(ctx, `WITH paid AS (UPDATE claims SET paid_at = $2, paid_on = $3, paid_cents = $4, receipt_number = $5
			WHERE id = $1 AND status = 'APPROVED' AND paid_at IS NULL RETURNING *) SELECT `+claimCols+` FROM paid`+claimJoin,
			claimID, now, paidOn, cents, receiptNumber))
		if errors.Is(err, ErrNotFound) {
			return s.whyNot(ctx, tx, claimID, ErrNotApproved)
		}
		if err != nil {
			return err
		}
		return addEvent(ctx, tx, out.ID, Paid, adminID, now, receiptNumber)
	})
	return out, err
}

// whyNot explains an update that matched no claim: there is no such claim, it
// has been paid, or it is in the wrong state, which is wrongState.
func (s *Store) whyNot(ctx context.Context, tx pgx.Tx, claimID string, wrongState error) error {
	var paid bool
	err := tx.QueryRow(ctx, `SELECT paid_at IS NOT NULL FROM claims WHERE id = $1`, claimID).Scan(&paid)
	if err != nil {
		return found(err)
	}
	if paid && wrongState != ErrDecided {
		return ErrAlreadyPaid
	}
	return wrongState
}
