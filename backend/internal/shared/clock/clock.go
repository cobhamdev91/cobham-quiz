// Package clock provides an injectable time abstraction for deterministic testing.
package clock

import (
	"sync"
	"time"
)

// Clock supplies the current UTC timestamp.
type Clock interface {
	// Now returns the current time in UTC.
	Now() time.Time
}

// RealClock reads wall-clock UTC time from the host operating system.
type RealClock struct{}

// Now returns time.Now().UTC().
func (RealClock) Now() time.Time {
	return time.Now().UTC()
}

// FixedClock provides a thread-safe controllable clock for deterministic unit tests.
type FixedClock struct {
	mu      sync.RWMutex
	current time.Time
}

// NewFixed constructs a FixedClock initialized to the supplied timestamp in UTC.
func NewFixed(t time.Time) *FixedClock {
	return &FixedClock{current: t.UTC()}
}

// Now returns the fixed timestamp in UTC.
func (c *FixedClock) Now() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.current
}

// Set updates the fixed clock to t in UTC.
func (c *FixedClock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.current = t.UTC()
}

// Advance moves the fixed clock forward by d.
func (c *FixedClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.current = c.current.Add(d)
}
