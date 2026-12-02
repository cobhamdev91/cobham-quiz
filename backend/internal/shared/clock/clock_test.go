package clock_test

import (
	"testing"
	"time"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
)

func TestFixedClock_UTCAndAdvance(t *testing.T) {
	bkk := time.FixedZone("UTC+7", 7*3600)
	start := time.Date(2026, 12, 2, 12, 0, 0, 0, bkk)
	fc := clock.NewFixed(start)

	if fc.Now().Location() != time.UTC || !fc.Now().Equal(start) {
		t.Fatalf("expected UTC normalized timestamp, got %v", fc.Now())
	}

	fc.Advance(90 * time.Second)
	if !fc.Now().Equal(start.UTC().Add(90 * time.Second)) {
		t.Fatalf("expected +90s advance, got %v", fc.Now())
	}

	next := start.Add(5 * time.Hour)
	fc.Set(next)
	if fc.Now().Location() != time.UTC || !fc.Now().Equal(next) {
		t.Fatalf("expected Set to normalize to UTC, got %v", fc.Now())
	}
}

func TestRealClock_ReturnsUTC(t *testing.T) {
	rc := clock.RealClock{}
	now := rc.Now()
	if now.Location() != time.UTC || now.IsZero() {
		t.Fatalf("expected non-zero UTC time, got %v", now)
	}
}
