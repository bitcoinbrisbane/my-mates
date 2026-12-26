// Package cover holds the rules for sizes, prices and what each size covers.
// The prices and limits are samples from the first mocks, not worked-out numbers.
package cover

import "github.com/bitcoinbrisbane/my-mates/api/internal/usererr"

type Size string

const (
	Small  Size = "SMALL"
	Medium Size = "MEDIUM"
	Large  Size = "LARGE"
)

type Kind string

const (
	ExpiredMeter Kind = "EXPIRED_METER"
	Overstay     Kind = "OVERSTAY"
	LoadingZone  Kind = "LOADING_ZONE"
	NoStopping   Kind = "NO_STOPPING"
	Towing       Kind = "TOWING"
)

// ClaimsPerYear is the same for every size.
const ClaimsPerYear = 2

const ErrUnknownPlan = usererr.Error("no plan with that size and number of parks")

// Plan is one size of cover. Money is in Australian cents.
type Plan struct {
	Size       Size
	LimitCents int
	Covers     []Kind
	prices     map[int]int // parks a month -> cents a month
}

// ParksOptions are the monthly allowances a member can choose.
var ParksOptions = []int{10, 20, 40}

var Plans = []Plan{
	{Small, 150_00, []Kind{ExpiredMeter, Overstay}, map[int]int{10: 6_00, 20: 9_00, 40: 14_00}},
	{Medium, 350_00, []Kind{ExpiredMeter, Overstay, LoadingZone, NoStopping}, map[int]int{10: 11_00, 20: 16_00, 40: 24_00}},
	{Large, 800_00, []Kind{ExpiredMeter, Overstay, LoadingZone, NoStopping, Towing}, map[int]int{10: 18_00, 20: 26_00, 40: 39_00}},
}

func Find(size Size) (Plan, error) {
	for _, p := range Plans {
		if p.Size == size {
			return p, nil
		}
	}
	return Plan{}, ErrUnknownPlan
}

// Price returns the monthly price in cents.
func (p Plan) Price(parks int) (int, error) {
	c, ok := p.prices[parks]
	if !ok {
		return 0, ErrUnknownPlan
	}
	return c, nil
}

func (p Plan) Includes(k Kind) bool {
	for _, c := range p.Covers {
		if c == k {
			return true
		}
	}
	return false
}
