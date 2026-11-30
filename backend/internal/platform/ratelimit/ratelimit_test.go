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
