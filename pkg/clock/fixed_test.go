package clock_test

import (
	"sync"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/stretchr/testify/assert"
)

func TestFixed(t *testing.T) {
	t.Parallel()

	start := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)

	t.Run("returns the instant it holds", func(t *testing.T) {
		t.Parallel()

		c := clock.NewFixed(start)

		assert.Equal(t, start, c.Now())
		assert.Equal(t, start, c.Now())
	})

	t.Run("Set replaces the instant", func(t *testing.T) {
		t.Parallel()

		c := clock.NewFixed(start)
		c.Set(start.Add(time.Hour))

		assert.Equal(t, start.Add(time.Hour), c.Now())
	})

	t.Run("Advance moves the instant forward", func(t *testing.T) {
		t.Parallel()

		c := clock.NewFixed(start)
		c.Advance(time.Minute)
		c.Advance(time.Minute)

		assert.Equal(t, start.Add(2*time.Minute), c.Now())
	})

	t.Run("Advance is safe for concurrent use", func(t *testing.T) {
		t.Parallel()

		c := clock.NewFixed(start)

		var wg sync.WaitGroup
		for range 100 {
			wg.Go(func() {
				c.Advance(time.Second)
				_ = c.Now()
			})
		}
		wg.Wait()

		assert.Equal(t, start.Add(100*time.Second), c.Now())
	})

	t.Run("Set is safe for concurrent use", func(t *testing.T) {
		t.Parallel()

		c := clock.NewFixed(start)

		set := make([]time.Time, 100)
		var wg sync.WaitGroup
		for i := range set {
			set[i] = start.Add(time.Duration(i) * time.Second)
			wg.Go(func() {
				c.Set(set[i])
				_ = c.Now()
			})
		}
		wg.Wait()

		assert.Contains(t, set, c.Now())
	})

	t.Run("AfterFunc runs once Advance reaches its deadline", func(t *testing.T) {
		t.Parallel()

		c := clock.NewFixed(start)

		ran := 0
		c.AfterFunc(time.Hour, func() { ran++ })

		c.Advance(time.Hour - time.Nanosecond)
		assert.Equal(t, 0, ran)

		c.Advance(time.Nanosecond)
		assert.Equal(t, 1, ran)

		c.Advance(time.Hour)
		assert.Equal(t, 1, ran)
	})

	t.Run("AfterFunc runs once Set passes its deadline", func(t *testing.T) {
		t.Parallel()

		c := clock.NewFixed(start)

		ran := false
		c.AfterFunc(time.Hour, func() { ran = true })
		c.Set(start.Add(2 * time.Hour))

		assert.True(t, ran)
	})

	t.Run("AfterFunc runs due functions in deadline order", func(t *testing.T) {
		t.Parallel()

		c := clock.NewFixed(start)

		var order []string
		c.AfterFunc(2*time.Hour, func() { order = append(order, "second") })
		c.AfterFunc(time.Hour, func() { order = append(order, "first") })
		c.AfterFunc(3*time.Hour, func() { order = append(order, "never") })
		c.Advance(2 * time.Hour)

		assert.Equal(t, []string{"first", "second"}, order)
	})

	t.Run("a function AfterFunc runs can read the clock", func(t *testing.T) {
		t.Parallel()

		c := clock.NewFixed(start)

		var read time.Time
		c.AfterFunc(time.Hour, func() { read = c.Now() })
		c.Advance(time.Hour)

		assert.Equal(t, start.Add(time.Hour), read)
	})

	t.Run("Stop keeps a pending function from running", func(t *testing.T) {
		t.Parallel()

		c := clock.NewFixed(start)

		ran := false
		timer := c.AfterFunc(time.Hour, func() { ran = true })

		assert.True(t, timer.Stop())
		assert.False(t, timer.Stop())

		c.Advance(time.Hour)
		assert.False(t, ran)
	})

	t.Run("Stop keeps a function due in the same move from running", func(t *testing.T) {
		t.Parallel()

		c := clock.NewFixed(start)

		var second clock.Timer
		stopped, ran := false, false
		c.AfterFunc(time.Hour, func() { stopped = second.Stop() })
		second = c.AfterFunc(time.Hour, func() { ran = true })
		c.Advance(time.Hour)

		assert.True(t, stopped)
		assert.False(t, ran)
	})

	t.Run("Stop reports a function that already ran", func(t *testing.T) {
		t.Parallel()

		c := clock.NewFixed(start)

		timer := c.AfterFunc(time.Hour, func() {})
		c.Advance(time.Hour)

		assert.False(t, timer.Stop())
	})
}

func TestNew(t *testing.T) {
	t.Parallel()

	before := time.Now() //nolint:forbidigo // bounds the real clock under test
	now := clock.New().Now()
	after := time.Now() //nolint:forbidigo // bounds the real clock under test

	assert.False(t, now.Before(before))
	assert.False(t, now.After(after))
}

func TestNewAfterFunc(t *testing.T) {
	t.Parallel()

	ran := make(chan struct{})
	clock.New().AfterFunc(time.Millisecond, func() { close(ran) })

	select {
	case <-ran:
	case <-time.After(5 * time.Second):
		t.Fatal("the wall clock never ran the function")
	}

	assert.True(t, clock.New().AfterFunc(time.Hour, func() {}).Stop())
}
