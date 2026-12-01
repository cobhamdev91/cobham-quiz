package room

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

func boolPtr(v bool) *bool { return &v }

func TestNormalizeRoomConfigInvariants(t *testing.T) {
	if _, _, _, _, err := NormalizeRoomConfig("unknown_mode", nil, nil, nil, 0); err == nil {
		t.Fatal("expected unknown mode to fail")
	} else {
		var ae *apperr.AppError
		if !errors.As(err, &ae) || ae.Code != apperr.ErrGameModeNotFound {
			t.Fatalf("expected ErrGameModeNotFound, got %v", err)
		}
	}

	if _, _, _, _, err := NormalizeRoomConfig(ModeSpeedRace, json.RawMessage(`{"rules":{"navigationMode":"free_sheet"}}`), nil, nil, 0); err == nil {
		t.Fatal("expected free_sheet in multiplayer room to fail")
	} else {
		var ae *apperr.AppError
		if !errors.As(err, &ae) || ae.Code != apperr.ErrValidation || ae.Params["reason"] != "room_requires_sequential" {
			t.Fatalf("unexpected error for free_sheet: %v", err)
		}
	}

	if _, _, _, _, err := NormalizeRoomConfig(ModeSpeedRace, json.RawMessage(`{"rules":{"revealTiming":"immediate"}}`), nil, nil, 0); err == nil {
		t.Fatal("expected immediate reveal in multiplayer room to fail")
	} else {
		var ae *apperr.AppError
		if !errors.As(err, &ae) || ae.Code != apperr.ErrValidation || ae.Params["reason"] != "multiplayer_disallows_immediate_reveal" {
			t.Fatalf("unexpected error for immediate reveal: %v", err)
		}
	}

	cfg, hostPlays, lateJoin, maxPlayers, err := NormalizeRoomConfig(ModeOneVsOne, nil, nil, boolPtr(true), 20)
	if err != nil {
		t.Fatalf("NormalizeRoomConfig 1v1: %v", err)
	}
	if !hostPlays || lateJoin || maxPlayers != 2 {
		t.Fatalf("1v1 invariant mismatch: hostPlays=%v lateJoin=%v maxPlayers=%d", hostPlays, lateJoin, maxPlayers)
	}
	if cfg.Rules.QuestionTimeLimitSec != 20 {
		t.Fatalf("expected 1v1 time limit 20, got %d", cfg.Rules.QuestionTimeLimitSec)
	}

	liveCfg, liveHostPlays, _, _, err := NormalizeRoomConfig(
		ModeLiveQuiz,
		json.RawMessage(`{"rules":{"questionTimeLimitSec":0,"speedBonusEnabled":true}}`),
		nil, nil, 50,
	)
	if err != nil {
		t.Fatalf("NormalizeRoomConfig live_quiz untimed: %v", err)
	}
	if liveHostPlays {
		t.Fatal("expected live_quiz default hostParticipates=false")
	}
	if liveCfg.Rules.QuestionTimeLimitSec != 0 || liveCfg.Rules.SpeedBonusEnabled {
		t.Fatalf("expected untimed live_quiz to keep 0s and disable speed bonus, got %+v", liveCfg.Rules)
	}

	coopCfg, coopHostPlays, coopLate, _, err := NormalizeRoomConfig(
		ModeTeamCoop,
		json.RawMessage(`{"rules":{"maxLives":3},"teamConfig":{"teamAnswerPolicy":"consensus_coop","consensusRule":"captain_lock","teamAggregation":"avg"}}`),
		nil, nil, 16,
	)
	if err != nil {
		t.Fatalf("NormalizeRoomConfig team_coop: %v", err)
	}
	if !coopHostPlays || coopLate || coopCfg.Rules.MaxLives != 3 || coopCfg.TeamConfig.ConsensusRule != ConsensusCaptainLock {
		t.Fatalf("unexpected team_coop config: hostPlays=%v late=%v cfg=%+v", coopHostPlays, coopLate, coopCfg)
	}
}

func TestSortLeaderboardAndTeamRankings(t *testing.T) {
	m1 := uuid.New()
	m2 := uuid.New()
	m3 := uuid.New()
	entries := []PublicLeaderboardEntry{
		{MemberID: m1, DisplayName: "SlowTie", Score: 300, CorrectCount: 2, TotalLatencyMs: 5000, Status: "active"},
		{MemberID: m2, DisplayName: "FastTie", Score: 300, CorrectCount: 2, TotalLatencyMs: 2100, Status: "active"},
		{MemberID: m3, DisplayName: "ElimLeader", Score: 400, CorrectCount: 3, TotalLatencyMs: 1000, Status: "eliminated"},
	}
	SortLeaderboardEntries(entries, nil)
	if entries[0].MemberID != m2 || entries[0].Rank != 1 || entries[2].MemberID != m3 {
		t.Fatalf("unexpected survival/latency ranking: %+v", entries)
	}

	// Forfeit override puts non-forfeiter #1 even when trailing in score.
	SortLeaderboardEntries(entries[:2], &m2)
	if entries[0].MemberID != m1 || entries[1].MemberID != m2 {
		t.Fatalf("expected non-forfeiter %s to rank first, got %+v", m1, entries[:2])
	}

	t1 := uuid.New()
	t2 := uuid.New()
	teams := []PublicTeamLeaderboardEntry{
		{TeamID: t1, Name: "Blue", Score: 500, Status: TeamStatusEliminated},
		{TeamID: t2, Name: "Red", Score: 350, Streak: 2, Status: TeamStatusActive},
	}
	SortTeamLeaderboardEntries(teams)
	if teams[0].TeamID != t2 || teams[0].Rank != 1 {
		t.Fatalf("expected active team Red #1 ahead of eliminated Blue, got %+v", teams)
	}
}
