// exp2_timing_test.go - Experiment 2: can we keep track of a busy rush and time it?
// Run: go test -run Exp2 -v -count=1
package ticketsales

import (
	"math/rand"
	"sort"
	"testing"
	"time"
)

func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(float64(len(sorted)-1) * p)
	return sorted[idx]
}

// 2a. Time every rush, count every outcome with live counters, repeat 100 times.
func TestExp2_TimingAndCounters(t *testing.T) {
	const runs = 100
	cases := []struct {
		name        string
		capacity, n int
		qty         func() int
	}{
		{"cap 100, 1,000 requests of 1", 100, 1000, func() int { return 1 }},
		{"cap 50, 200 requests of 2", 50, 200, func() int { return 2 }},
		{"cap 100, 500 mixed 1-4", 100, 500, func() int { return rand.Intn(4) + 1 }},
		{"cap 1,000, 10,000 mixed 1-4", 1000, 10000, func() int { return rand.Intn(4) + 1 }},
	}
	for _, c := range cases {
		var rushTimes []time.Duration
		var latencies []time.Duration
		var firstRun time.Duration
		bad := 0
		for run := 0; run < runs; run++ {
			show := newShow(t, c.capacity)
			var stats Stats
			results, elapsed := Rush(show, makeRequests(c.n, c.qty), &stats)

			confirmed, rejected, sold := totals(results)
			// live counters must agree with the final results
			if int(stats.Done.Load()) != c.n || int(stats.Started.Load()) != c.n ||
				int(stats.Confirmed.Load()) != confirmed || int(stats.Rejected.Load()) != rejected ||
				int(stats.SeatsSold.Load()) != sold {
				bad++
				t.Errorf("%s run %d: counters disagree with results", c.name, run)
			}
			if sold+show.Remaining() != c.capacity || show.Remaining() < 0 {
				bad++
				t.Errorf("%s run %d: sold %d + remaining %d != capacity %d", c.name, run, sold, show.Remaining(), c.capacity)
			}
			if run == 0 {
				firstRun = elapsed
			}
			rushTimes = append(rushTimes, elapsed)
			for _, r := range results {
				latencies = append(latencies, r.Latency)
			}
		}
		sort.Slice(rushTimes, func(i, j int) bool { return rushTimes[i] < rushTimes[j] })
		sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
		var total time.Duration
		for _, d := range rushTimes {
			total += d
		}
		t.Logf("%s", c.name)
		t.Logf("   bad runs: %d of %d", bad, runs)
		t.Logf("   whole rush:  fastest=%v  median=%v  average=%v  slowest=%v  (first run: %v)",
			rushTimes[0], percentile(rushTimes, 0.5), total/time.Duration(runs), rushTimes[len(rushTimes)-1], firstRun)
		t.Logf("   per request: median=%v  95th percentile=%v  slowest=%v",
			percentile(latencies, 0.5), percentile(latencies, 0.95), latencies[len(latencies)-1])
	}
}

// 2b. Watch a rush while it is happening: a separate goroutine reads the live counter.
func TestExp2_LiveProgress(t *testing.T) {
	const capacity, n = 100, 50000
	show := newShow(t, capacity)
	var stats Stats
	finished := make(chan struct{})
	sampled := make(chan []int64)

	go func() {
		var samples []int64
		ticker := time.NewTicker(200 * time.Microsecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				samples = append(samples, stats.Done.Load())
			case <-finished:
				sampled <- samples // hand the samples back safely
				return
			}
		}
	}()

	results, elapsed := Rush(show, makeRequests(n, func() int { return rand.Intn(4) + 1 }), &stats)
	close(finished)
	samples := <-sampled

	for i := 1; i < len(samples); i++ {
		if samples[i] < samples[i-1] {
			t.Errorf("progress counter went backwards: %d then %d", samples[i-1], samples[i])
		}
	}
	if len(results) != n || stats.Done.Load() != int64(n) {
		t.Errorf("rush did not finish all requests: %d of %d", stats.Done.Load(), n)
	}
	t.Logf("%d requests took %v; %d live progress samples taken during the rush, never decreased, ended at %d",
		n, elapsed, len(samples), stats.Done.Load())
	if len(samples) > 0 {
		t.Logf("first sample: %d done, last sample: %d done", samples[0], samples[len(samples)-1])
	}
}