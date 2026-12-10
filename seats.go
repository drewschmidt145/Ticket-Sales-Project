// seats.go - the ticket-selling core that both experiments test.
package ticketsales

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

type Request struct {
	CustomerID int
	Quantity   int
}

type Result struct {
	Request   Request
	Confirmed bool
	Reason    string        // "confirmed", "invalid quantity", "not enough seats", "sold out"
	Latency   time.Duration // time from the rush starting until this request had its outcome
}

// Show holds the seat count. All changes go through the mutex.
type Show struct {
	mu        sync.Mutex
	capacity  int
	remaining int
}

func NewShow(capacity int) (*Show, error) {
	if capacity < 1 {
		return nil, errors.New("capacity must be a positive whole number")
	}
	return &Show{capacity: capacity, remaining: capacity}, nil
}

func (s *Show) Capacity() int { return s.capacity }

func (s *Show) Remaining() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.remaining
}

// Purchase is all-or-nothing. Check and subtract happen under one lock.
func (s *Show) Purchase(req Request) Result {
	start := time.Now()
	// Validate before touching shared state.
	if req.Quantity < 1 || req.Quantity > 4 {
		return Result{req, false, "invalid quantity", time.Since(start)}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.remaining == 0 {
		return Result{req, false, "sold out", time.Since(start)}
	}
	if req.Quantity > s.remaining {
		return Result{req, false, "not enough seats", time.Since(start)}
	}
	s.remaining -= req.Quantity
	return Result{req, true, "confirmed", time.Since(start)}
}

// Stats are live counters that can be read while a rush is still running.
type Stats struct {
	Started   atomic.Int64
	Done      atomic.Int64
	Confirmed atomic.Int64
	Rejected  atomic.Int64
	SeatsSold atomic.Int64
}

// Rush starts one goroutine per request and waits for all of them.
// stats may be nil. Returns every outcome and the total rush time.
func Rush(show *Show, reqs []Request, stats *Stats) ([]Result, time.Duration) {
	results := make([]Result, len(reqs)) // each goroutine writes only its own slot
	var wg sync.WaitGroup
	start := time.Now()
	for i, r := range reqs {
		wg.Add(1)
		go func(i int, r Request) {
			defer wg.Done()
			if stats != nil {
				stats.Started.Add(1)
			}
			res := show.Purchase(r)
			res.Latency = time.Since(start) // what the customer waited since the rush began
			results[i] = res
			if stats != nil {
				if res.Confirmed {
					stats.Confirmed.Add(1)
					stats.SeatsSold.Add(int64(r.Quantity))
				} else {
					stats.Rejected.Add(1)
				}
				stats.Done.Add(1)
			}
		}(i, r)
	}
	wg.Wait()
	return results, time.Since(start)
}