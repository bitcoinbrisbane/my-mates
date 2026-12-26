// Package store keeps members, parking sessions and claims.
// It is in memory for now, so everything resets when the server restarts.
package store

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/bitcoinbrisbane/my-mates/api/internal/cover"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrAlreadyParked = errors.New("you already have a parking session running")
	ErrNoParksLeft   = errors.New("no parks left this month")
	ErrNoClaimsLeft  = errors.New("no claims left this year")
	ErrNotCovered    = errors.New("your cover doesn't include that")
	ErrOutsidePark   = errors.New("that happened outside this parking session")
	ErrBadTimes      = errors.New("the time to move by must be in the future")
	ErrBadAmount     = errors.New("the amount must be more than zero")
	ErrBadLocation   = errors.New("a location is needed")
	ErrDecided       = errors.New("that claim has already been decided")
)

type Member struct {
	ID, Name, Plate string
	Size            cover.Size
	ParksPerMonth   int
}

type Session struct {
	ID, MemberID, Location string
	StartedAt, MoveBy      time.Time
	EndedAt                *time.Time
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
	DecidedBy               string
	DecidedAt               *time.Time
}

type Store struct {
	mu       sync.Mutex
	now      func() time.Time
	zone     *time.Location
	seq      int
	members  map[string]Member
	sessions []Session
	claims   []Claim
}

func New(now func() time.Time, zone *time.Location) *Store {
	return &Store{now: now, zone: zone, members: map[string]Member{}}
}

func (s *Store) id(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s_%d", prefix, s.seq)
}

func (s *Store) PutMember(m Member) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.members[m.ID] = m
}

func (s *Store) Member(id string) (Member, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.members[id]
	if !ok {
		return Member{}, ErrNotFound
	}
	return m, nil
}

func (s *Store) parksUsed(memberID string) int {
	t := s.now().In(s.zone)
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, s.zone)
	n := 0
	for _, x := range s.sessions {
		if x.MemberID == memberID && !x.StartedAt.Before(start) {
			n++
		}
	}
	return n
}

// ParksUsed counts sessions started this calendar month.
func (s *Store) ParksUsed(memberID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.parksUsed(memberID)
}

func (s *Store) claimsUsed(memberID string) int {
	since := s.now().AddDate(-1, 0, 0)
	n := 0
	for _, c := range s.claims {
		if c.MemberID == memberID && c.Status != Declined && c.CreatedAt.After(since) {
			n++
		}
	}
	return n
}

// ClaimsUsed counts claims in the last 12 months. Declined claims don't count.
func (s *Store) ClaimsUsed(memberID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.claimsUsed(memberID)
}

func (s *Store) Active(memberID string) *Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active(memberID)
}

func (s *Store) active(memberID string) *Session {
	for _, x := range s.sessions {
		if x.MemberID == memberID && x.EndedAt == nil {
			return &x
		}
	}
	return nil
}

func (s *Store) StartParking(memberID, location string, moveBy time.Time) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.members[memberID]
	now := s.now()
	switch {
	case !ok:
		return Session{}, ErrNotFound
	case strings.TrimSpace(location) == "":
		return Session{}, ErrBadLocation
	case !moveBy.After(now):
		return Session{}, ErrBadTimes
	case s.active(memberID) != nil:
		return Session{}, ErrAlreadyParked
	case s.parksUsed(memberID) >= m.ParksPerMonth:
		return Session{}, ErrNoParksLeft
	}
	x := Session{ID: s.id("park"), MemberID: memberID, Location: strings.TrimSpace(location), StartedAt: now, MoveBy: moveBy}
	s.sessions = append(s.sessions, x)
	return x, nil
}

func (s *Store) EndParking(memberID string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.sessions {
		x := &s.sessions[i]
		if x.MemberID == memberID && x.EndedAt == nil {
			now := s.now()
			x.EndedAt = &now
			return *x, nil
		}
	}
	return Session{}, ErrNotFound
}

func (s *Store) SubmitClaim(memberID, sessionID string, kind cover.Kind, amountCents int, happenedAt time.Time) (Claim, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.members[memberID]
	if !ok {
		return Claim{}, ErrNotFound
	}
	var park *Session
	for i := range s.sessions {
		if s.sessions[i].ID == sessionID && s.sessions[i].MemberID == memberID {
			park = &s.sessions[i]
		}
	}
	if park == nil {
		return Claim{}, ErrNotFound
	}
	plan, err := cover.Find(m.Size)
	if err != nil {
		return Claim{}, err
	}
	now := s.now()
	switch {
	case amountCents <= 0:
		return Claim{}, ErrBadAmount
	case !plan.Includes(kind):
		return Claim{}, ErrNotCovered
	case happenedAt.Before(park.StartedAt), happenedAt.After(now),
		park.EndedAt != nil && happenedAt.After(*park.EndedAt):
		return Claim{}, ErrOutsidePark
	case s.claimsUsed(memberID) >= cover.ClaimsPerYear:
		return Claim{}, ErrNoClaimsLeft
	}
	c := Claim{ID: s.id("claim"), MemberID: memberID, SessionID: sessionID, Kind: kind, AmountCents: amountCents,
		PayableCents: min(amountCents, plan.LimitCents), HappenedAt: happenedAt, CreatedAt: now, Status: Pending}
	s.claims = append(s.claims, c)
	return c, nil
}

// Claims lists claims, newest first. Empty filters match everything.
func (s *Store) Claims(memberID string, status ClaimStatus) []Claim {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Claim{}
	for i := len(s.claims) - 1; i >= 0; i-- {
		c := s.claims[i]
		if (memberID == "" || c.MemberID == memberID) && (status == "" || c.Status == status) {
			out = append(out, c)
		}
	}
	return out
}

func (s *Store) DecideClaim(adminID, claimID string, approve bool) (Claim, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.claims {
		c := &s.claims[i]
		if c.ID != claimID {
			continue
		}
		if c.Status != Pending {
			return Claim{}, ErrDecided
		}
		now := s.now()
		c.Status, c.DecidedBy, c.DecidedAt = Declined, adminID, &now
		if approve {
			c.Status = Approved
		}
		return *c, nil
	}
	return Claim{}, ErrNotFound
}
