// exp1_concurrency_test.go - Experiment 1: does Go handle many requests at once correctly?
// Run: go test -run Exp1 -v -count=1
package ticketsales

import (
	"math/rand"
	"runtime"
	"sync"
	"testing"
)

func newShow(t *testing.T, capacity int) *Show {
	t.Helper()
	s, err := NewShow(capacity)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func makeRequests(n int, qty func() int) []Request {
	reqs := make([]Request, n)
	for i := range reqs {
		reqs[i] = Request{CustomerID: i + 1, Quantity: qty()}
	}
	return reqs
}

func totals(results []Result) (confirmed, rejected, sold int) {
	for _, r := range results {
		if r.Confirmed {
			confirmed++
			sold += r.Request.Quantity
		} else {
			rejected++
		}
	}
	return
}

// 1a. The sample table from the scenario, one request at a time, in order.
func TestExp1_SampleDataInOrder(t *testing.T) {
	show := newShow(t, 10)
	steps := []struct {
		name       string
		qty        int
		wantOK     bool
		wantReason string
		wantRemain int
	}{
		{"A", 4, true, "confirmed", 6},
		{"B", 4, true, "confirmed", 2},
		{"C", 3, false, "not enough seats", 2}, // 3 when 2 remain: rejected, nothing changes
		{"D", 2, true, "confirmed", 0},         // a later request for 2 still succeeds
		{"E", 1, false, "sold out", 0},
		{"F", 0, false, "invalid quantity", 0},
		{"G", 5, false, "invalid quantity", 0},
	}
	for i, s := range steps {
		got := show.Purchase(Request{CustomerID: i + 1, Quantity: s.qty})
		if got.Confirmed != s.wantOK || got.Reason != s.wantReason || show.Remaining() != s.wantRemain {
			t.Errorf("request %s: got (%v, %q, remaining %d), want (%v, %q, remaining %d)",
				s.name, got.Confirmed, got.Reason, show.Remaining(), s.wantOK, s.wantReason, s.wantRemain)
		} else {
			t.Logf("request %s qty %d -> %-16s remaining %d  OK", s.name, s.qty, got.Reason, show.Remaining())
		}
	}
}

// 1b. Boundary and invalid cases that are not about concurrency.
func TestExp1_InvalidCapacityAndQuantities(t *testing.T) {
	for _, c := range []int{0, -1, -100} {
		if _, err := NewShow(c); err == nil {
			t.Errorf("capacity %d should be refused", c)
		}
	}
	show := newShow(t, 5)
	for _, q := range []int{-1, 0, 5, 100} {
		r := show.Purchase(Request{1, q})
		if r.Confirmed || r.Reason != "invalid quantity" {
			t.Errorf("quantity %d should be invalid, got %+v", q, r)
		}
	}
	if show.Remaining() != 5 {
		t.Errorf("invalid requests changed the seat count: remaining %d", show.Remaining())
	}
	// boundaries 1 and 4 are valid
	if r := show.Purchase(Request{1, 1}); !r.Confirmed {
		t.Error("quantity 1 should be valid")
	}
	if r := show.Purchase(Request{2, 4}); !r.Confirmed {
		t.Error("quantity 4 should be valid")
	}
}

// 1c. Simultaneous rushes, repeated 100 times, invariants checked every run.
func TestExp1_RushInvariants(t *testing.T) {
	const runs = 100
	cases := []struct {
		name          string
		capacity, n   int
		qty           func() int
		wantConfirmed int // -1 = not fixed, only check invariants
	}{
		{"cap 100, 1000 requests of 1", 100, 1000, func() int { return 1 }, 100},
		{"cap 50, 200 requests of 2", 50, 200, func() int { return 2 }, 25},
		{"cap 100, 500 mixed 1-4", 100, 500, func() int { return rand.Intn(4) + 1 }, -1},
		{"cap 100, 500 mixed incl. invalid 0 and 5", 100, 500, func() int { return rand.Intn(6) }, -1},
		{"cap 7, 300 requests of 3 (leftover seat)", 7, 300, func() int { return 3 }, 2},
	}
	for _, c := range cases {
		bad := 0
		for run := 0; run < runs; run++ {
			show := newShow(t, c.capacity)
			reqs := makeRequests(c.n, c.qty)
			results, _ := Rush(show, reqs, nil)

			confirmed, rejected, sold := totals(results)
			remaining := show.Remaining()
			ok := true
			if len(results) != c.n || confirmed+rejected != c.n {
				ok = false // an outcome was lost or doubled
			}
			if sold+remaining != c.capacity || remaining < 0 {
				ok = false
			}
			if c.wantConfirmed >= 0 && confirmed != c.wantConfirmed {
				ok = false
			}
			for _, r := range results {
				if r.Request.Quantity < 1 || r.Request.Quantity > 4 {
					if r.Confirmed || r.Reason != "invalid quantity" {
						ok = false // invalid requests must always be refused
					}
				}
			}
			if !ok {
				bad++
				t.Errorf("%s run %d: confirmed=%d rejected=%d sold=%d remaining=%d", c.name, run, confirmed, rejected, sold, remaining)
			}
		}
		t.Logf("%-45s runs=%d bad runs=%d", c.name, runs, bad)
	}
}

// 1d. Failure demo: the same logic WITHOUT the lock, with a yield between check and update.
// This documents what the bug looks like. It only logs; it never fails the test.
// Run with: go test -run Unsafe -v -count=1   (do NOT add -race, or the race detector stops it)
type unsafeShow struct{ remaining int }

func (u *unsafeShow) Purchase(q int) bool {
	if q > u.remaining {
		return false
	}
	seen := u.remaining
	runtime.Gosched() // let other goroutines run between the check and the update
	u.remaining = seen - q
	return true
}

func TestExp1_UnsafeVersionDemo(t *testing.T) {
	const capacity, n, runs = 100, 1000, 20
	oversold := 0
	for run := 0; run < runs; run++ {
		u := &unsafeShow{remaining: capacity}
		var wg sync.WaitGroup
		var mu sync.Mutex
		sold := 0
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if u.Purchase(1) {
					mu.Lock()
					sold++
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		if sold > capacity || u.remaining < 0 || sold+u.remaining != capacity {
			oversold++
		}
	}
	t.Logf("UNSAFE (no lock): %d of %d runs broke the rules (sold more than capacity or counts did not add up)", oversold, runs)
}