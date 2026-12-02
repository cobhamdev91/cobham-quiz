package ratelimit_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/ratelimit"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
)

func TestRateLimiter_LANSharedNAT(t *testing.T) {
	ctx := context.Background()
	clk := clock.NewFixed(time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))
	limiter := ratelimit.NewMemoryLimiter(clk, config.NetworkModeLAN)

	const sharedNATIP = "192.168.1.10"
	const bucket = "auth"

	for i := range 20 {
		subject := fmt.Sprintf("student-%d", i)
		allowed, err := limiter.Allow(ctx, subject, sharedNATIP, bucket)
		if err != nil {
			t.Fatalf("unexpected error on subject %s: %v", subject, err)
		}
		if !allowed {
			t.Fatalf("expected distinct subject %s behind LAN NAT to be allowed", subject)
		}
	}

	// Repeating the same subjectKey beyond its auth bucket threshold (10/min) must be blocked.
	const noisySubject = "noisy-user"
	for i := range 10 {
		allowed, err := limiter.Allow(ctx, noisySubject, sharedNATIP, bucket)
		if err != nil {
			t.Fatalf("unexpected error on noisy attempt %d: %v", i, err)
		}
		if !allowed {
			t.Fatalf("expected attempt %d within threshold to be allowed", i)
		}
	}

	allowed, err := limiter.Allow(ctx, noisySubject, sharedNATIP, bucket)
	if err != nil {
		t.Fatalf("unexpected error beyond threshold: %v", err)
	}
	if allowed {
		t.Fatalf("expected request beyond subject threshold to be blocked")
	}

	// Advancing clock past the 1-minute window resets allowance cleanly.
	clk.Advance(61 * time.Second)
	allowed, err = limiter.Allow(ctx, noisySubject, sharedNATIP, bucket)
	if err != nil {
		t.Fatalf("unexpected error after window reset: %v", err)
	}
	if !allowed {
		t.Fatalf("expected request after window expiration to be allowed")
	}
}

func TestRateLimiter_PrunesExpiredKeys(t *testing.T) {
	ctx := context.Background()
	clk := clock.NewFixed(time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))
	limiter := ratelimit.NewMemoryLimiter(clk, config.NetworkModePublic)

	for i := range 250 {
		ok, err := limiter.Allow(ctx, fmt.Sprintf("user-%d", i), fmt.Sprintf("198.51.100.%d", i%200+1), "default")
		if err != nil || !ok {
			t.Fatalf("unexpected failure on entry %d: ok=%v err=%v", i, ok, err)
		}
	}
	if limiter.EntryCount() == 0 {
		t.Fatalf("expected active entries before expiration")
	}

	clk.Advance(2 * time.Minute)
	if _, err := limiter.Allow(ctx, "fresh-user", "203.0.113.1", "default"); err != nil {
		t.Fatalf("unexpected error after clock advance: %v", err)
	}

	if got := limiter.EntryCount(); got > 10 {
		t.Fatalf("expected expired limiter entries to be pruned, still holding %d keys", got)
	}
}

func TestRateLimiter_HybridPerIPClass(t *testing.T) {
	ctx := context.Background()
	clk := clock.NewFixed(time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))
	limiter := ratelimit.NewMemoryLimiter(clk, config.NetworkModeHybrid)

	// Private LAN IP uses LAN NAT ceiling (300 auth reqs/min).
	for i := range 80 {
		ok, err := limiter.Allow(ctx, fmt.Sprintf("lan-stu-%d", i), "192.168.1.50", "auth")
		if err != nil || !ok {
			t.Fatalf("expected LAN client auth req %d to be allowed, ok=%v err=%v", i, ok, err)
		}
	}

	// WAN IP uses strict public ceiling (60 auth reqs/min).
	for i := range 60 {
		ok, err := limiter.Allow(ctx, fmt.Sprintf("wan-usr-%d", i), "203.0.113.50", "auth")
		if err != nil || !ok {
			t.Fatalf("expected WAN client auth req %d within 60/min allowed, ok=%v err=%v", i, ok, err)
		}
	}
	ok, err := limiter.Allow(ctx, "wan-usr-61", "203.0.113.50", "auth")
	if err != nil {
		t.Fatalf("unexpected err on 61st WAN auth req: %v", err)
	}
	if ok {
		t.Fatalf("expected 61st WAN auth req within 1m to be blocked in hybrid mode")
	}
}
