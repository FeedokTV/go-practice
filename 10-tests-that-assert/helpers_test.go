package teststhatassert

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func waitForGoroutines(t *testing.T, base int) bool {
	t.Helper()

	ticker := time.NewTicker(time.Millisecond * 50)
	timer := time.NewTimer(time.Second * 2)

	for {
		select {
		case <-ticker.C:
			if runtime.NumGoroutine() <= base {
				return true
			}
		case <-timer.C:
			return false
		}
	}
}

func counterProcessor() (func(Job) error, *atomic.Int64) {
	var calledCount atomic.Int64

	return func(j Job) error {
		calledCount.Add(1)
		return nil
	}, &calledCount
}

func normalProcessor() (func(Job) error, *int) {
	var mu sync.Mutex
	var maxInFlight int
	var inFlight atomic.Int32

	return func(j Job) error {
		defer func() {
			inFlight.Add(-1)
		}()
		inFlight.Add(1)

		mu.Lock()
		flightNow := int(inFlight.Load())
		if flightNow > maxInFlight {
			maxInFlight = flightNow
		}
		mu.Unlock()

		time.Sleep(20 * time.Millisecond)
		return nil
	}, &maxInFlight
}

// Break after N processed
func breakableProcessor(n int) (func(Job) error, *int, *atomic.Int64) {
	var calls atomic.Int64
	var inFlight atomic.Int32
	var mu sync.Mutex
	var maxInFlight int

	return func(j Job) error {
		defer func() {
			inFlight.Add(-1)
		}()
		curCall := calls.Add(1)
		inFlight.Add(1)

		mu.Lock()
		flightNow := int(inFlight.Load())
		if flightNow > maxInFlight {
			maxInFlight = flightNow
		}
		mu.Unlock()

		if next := int(curCall); next > n {
			return errors.New("oopsie")
		}

		time.Sleep(20 * time.Millisecond)
		return nil
	}, &maxInFlight, &calls
}
