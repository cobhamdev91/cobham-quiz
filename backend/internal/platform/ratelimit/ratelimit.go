// Package ratelimit provides NAT-aware rate limiting for LAN and Public network modes.
package ratelimit

import (
	"context"
	"sync"
	"time"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
)

// Limiter governs request allowance across subject keys and client IP addresses.
type Limiter interface {
	// Allow checks and records a request for the given subjectKey, IP address, and bucket.
	Allow(ctx context.Context, subjectKey string, ip string, bucket string) (bool, error)
}

// BucketPolicy defines per-subject and per-IP sliding-window thresholds for a bucket.
type BucketPolicy struct {
	Window          time.Duration
	MaxPerSubject   int
	MaxPerIP        int
}

// MemoryLimiter implements an in-memory, clock-driven sliding-window rate limiter.
type MemoryLimiter struct {
	mu       sync.Mutex
	clk      clock.Clock
	policies map[string]BucketPolicy
	entries  map[string][]time.Time
}

// NewMemoryLimiter constructs a MemoryLimiter tuned for the active network mode ("lan" or "public").
func NewMemoryLimiter(clk clock.Clock, networkMode string) *MemoryLimiter {
	if clk == nil {
		clk = clock.RealClock{}
	}

	isLAN := networkMode != config.NetworkModePublic
	authIPMax := 60
	apiIPMax := 180
	if isLAN {
		// Classroom/office Wi-Fi NAT shares one source IP across many simultaneous devices.
		authIPMax = 300
		apiIPMax = 1000
	}

	return &MemoryLimiter{
		clk: clk,
		policies: map[string]BucketPolicy{
			"auth": {
				Window:        time.Minute,
				MaxPerSubject: 10,
				MaxPerIP:      authIPMax,
			},
			"default": {
				Window:        time.Minute,
				MaxPerSubject: 60,
				MaxPerIP:      apiIPMax,
			},
		},
		entries: make(map[string][]time.Time),
	}
}

// Allow verifies whether a request for subjectKey and ip falls within bucket limits.
func (l *MemoryLimiter) Allow(_ context.Context, subjectKey string, ip string, bucket string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	policy, ok := l.policies[bucket]
	if !ok {
		policy = l.policies["default"]
	}

	now := l.clk.Now()
	cutoff := now.Add(-policy.Window)

	var (
		subjBucketKey string
		subjValid     []time.Time
		ipBucketKey   string
		ipValid       []time.Time
	)

	if subjectKey != "" && policy.MaxPerSubject > 0 {
		subjBucketKey = "subj:" + bucket + ":" + subjectKey
		subjValid = pruneWindow(l.entries[subjBucketKey], cutoff)
		if len(subjValid) >= policy.MaxPerSubject {
			l.entries[subjBucketKey] = subjValid
			return false, nil
		}
	}

	if ip != "" && policy.MaxPerIP > 0 {
		ipBucketKey = "ip:" + bucket + ":" + ip
		ipValid = pruneWindow(l.entries[ipBucketKey], cutoff)
		if len(ipValid) >= policy.MaxPerIP {
			l.entries[ipBucketKey] = ipValid
			return false, nil
		}
	}

	if subjBucketKey != "" {
		l.entries[subjBucketKey] = append(subjValid, now)
	}
	if ipBucketKey != "" {
		l.entries[ipBucketKey] = append(ipValid, now)
	}

	return true, nil
}

func pruneWindow(timestamps []time.Time, cutoff time.Time) []time.Time {
	idx := 0
	for idx < len(timestamps) && !timestamps[idx].After(cutoff) {
		idx++
	}
	if idx == 0 {
		return timestamps
	}
	remaining := make([]time.Time, len(timestamps)-idx)
	copy(remaining, timestamps[idx:])
	return remaining
}
