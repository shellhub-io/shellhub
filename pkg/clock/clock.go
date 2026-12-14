package clock

import (
	"slices"
	"sync"
	"time"
)

// Clock is where code reads the current time. A component receives one when it is built: the wall
// clock from [New] in production, a [Fixed] clock in a test.
type Clock interface {
	Now() time.Time
}

// Timers is a [Clock] that also runs a function once a span of its time has passed, so a test can
// move a timeout forward instead of waiting it out.
type Timers interface {
	Clock

	// AfterFunc runs f once d has passed on the clock, and returns a [Timer] that cancels it. The
	// wall clock runs f on its own goroutine; a [Fixed] clock runs it on the goroutine that moved
	// the clock, so f must not take a lock that goroutine holds.
	AfterFunc(d time.Duration, f func()) Timer
}

// Timer is a function [Timers.AfterFunc] scheduled to run.
type Timer interface {
	// Stop keeps the function from running. It returns false when the function was already
	// stopped or has started running, and it does not wait for a running function to return.
	Stop() bool
}

// New returns the wall clock. Production builds every service with it; a test passes a [Fixed]
// clock instead.
func New() Timers {
	return &realClock{}
}

type realClock struct{}

func (c *realClock) Now() time.Time {
	return time.Now() //nolint:forbidigo // the wall clock New hands to every component built for production
}

func (c *realClock) AfterFunc(d time.Duration, f func()) Timer {
	return time.AfterFunc(d, f)
}

// Fixed is a test clock that returns the instant it holds until Set or Advance moves it. It is safe
// for concurrent use, so a service under test can read it while the test moves it.
type Fixed struct {
	mu      sync.Mutex
	now     time.Time
	pending []*fixedTimer
}

// NewFixed returns a [Fixed] clock holding at.
func NewFixed(at time.Time) *Fixed {
	return &Fixed{now: at}
}

// Now returns the instant the clock holds.
func (f *Fixed) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.now
}

// Set makes the clock hold at, then runs every function [Fixed.AfterFunc] scheduled at or before
// it, as [Fixed.Advance] does.
func (f *Fixed) Set(at time.Time) {
	f.mu.Lock()
	f.now = at
	f.mu.Unlock()

	f.runDue()
}

// Advance moves the instant the clock holds by d; a negative d moves it back. It then runs every
// function [Fixed.AfterFunc] scheduled at or before the new instant, in the order of their
// deadlines and, for equal deadlines, in the order they were scheduled, on the caller's goroutine,
// and returns once they have returned. A Set or Advance running at the same time on another
// goroutine may take some of those functions and run them there instead.
func (f *Fixed) Advance(d time.Duration) {
	f.mu.Lock()
	f.now = f.now.Add(d)
	f.mu.Unlock()

	f.runDue()
}

// AfterFunc schedules fn to run on the first call to Set or Advance that leaves the clock at d past
// the instant it holds now or beyond. Nothing runs before that call, even when d is zero or
// negative; then Advance(0) runs it.
func (f *Fixed) AfterFunc(d time.Duration, fn func()) Timer {
	f.mu.Lock()
	defer f.mu.Unlock()

	timer := &fixedTimer{clock: f, at: f.now.Add(d), run: fn}
	f.pending = append(f.pending, timer)

	return timer
}

func (f *Fixed) runDue() {
	f.mu.Lock()

	var due []*fixedTimer
	f.pending = slices.DeleteFunc(f.pending, func(t *fixedTimer) bool {
		if t.at.After(f.now) {
			return false
		}

		due = append(due, t)

		return true
	})

	f.mu.Unlock()

	slices.SortStableFunc(due, func(a, b *fixedTimer) int { return a.at.Compare(b.at) })

	for _, t := range due {
		if f.settle(t) {
			t.run()
		}
	}
}

func (f *Fixed) settle(t *fixedTimer) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	if t.settled {
		return false
	}

	t.settled = true

	return true
}

type fixedTimer struct {
	clock   *Fixed
	at      time.Time
	run     func()
	settled bool
}

func (t *fixedTimer) Stop() bool {
	if !t.clock.settle(t) {
		return false
	}

	t.clock.mu.Lock()
	defer t.clock.mu.Unlock()

	t.clock.pending = slices.DeleteFunc(t.clock.pending, func(pending *fixedTimer) bool { return pending == t })

	return true
}
