package room

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"

	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

// ListRoomModes returns the canonical ordered presets exposed for host room creation.
func ListRoomModes() []RoomModeDescriptor {
	return []RoomModeDescriptor{
		{ID: ModeSpeedRace, DefaultConfig: defaultConfigForMode(ModeSpeedRace)},
		{ID: ModeOneVsOne, DefaultConfig: defaultConfigForMode(ModeOneVsOne)},
		{ID: ModeLiveQuiz, DefaultConfig: defaultConfigForMode(ModeLiveQuiz)},
		{ID: ModeTeamCoop, DefaultConfig: defaultConfigForMode(ModeTeamCoop)},
	}
}

func defaultConfigForMode(mode string) RoomConfig {
	switch mode {
	case ModeSpeedRace:
		return RoomConfig{
			Rules: RoomRules{
				QuestionTimeLimitSec:  20,
				ShuffleQuestions:      false,
				ShuffleOptions:        false,
				SpeedBonusEnabled:     true,
				SpeedBonusMax:         50,
				StreakBonusEnabled:    true,
				StreakStepBonus:       10,
				StreakMaxCap:          5,
				DifficultyMultiplier:  true,
				EarlyCloseOnAllSubmit: true,
				NavigationMode:        "sequential_locked",
				RevealTiming:          "on_question_end",
			},
		}
	case ModeOneVsOne:
		return RoomConfig{
			Rules: RoomRules{
				QuestionTimeLimitSec:  20,
				ShuffleQuestions:      false,
				ShuffleOptions:        false,
				SpeedBonusEnabled:     true,
				SpeedBonusMax:         50,
				StreakBonusEnabled:    true,
				StreakStepBonus:       10,
				StreakMaxCap:          5,
				DifficultyMultiplier:  true,
				StopOnLastSurvivor:    true,
				EarlyCloseOnAllSubmit: true,
				NavigationMode:        "sequential_locked",
				RevealTiming:          "on_question_end",
			},
		}
	case ModeLiveQuiz:
		return RoomConfig{
			Rules: RoomRules{
				QuestionTimeLimitSec:  20,
				ShuffleQuestions:      false,
				ShuffleOptions:        false,
				SpeedBonusEnabled:     true,
				SpeedBonusMax:         50,
				StreakBonusEnabled:    true,
				StreakStepBonus:       10,
				StreakMaxCap:          5,
				DifficultyMultiplier:  true,
				EarlyCloseOnAllSubmit: false,
				NavigationMode:        "sequential_locked",
				RevealTiming:          "on_question_end",
			},
		}
	case ModeTeamCoop:
		return RoomConfig{
			Rules: RoomRules{
				QuestionTimeLimitSec:  25,
				ShuffleQuestions:      false,
				ShuffleOptions:        false,
				SpeedBonusEnabled:     true,
				SpeedBonusMax:         50,
				StreakBonusEnabled:    true,
				StreakStepBonus:       10,
				StreakMaxCap:          5,
				DifficultyMultiplier:  true,
				EarlyCloseOnAllSubmit: true,
				NavigationMode:        "sequential_locked",
				RevealTiming:          "on_question_end",
			},
			TeamConfig: TeamConfig{
				TeamAnswerPolicy: TeamPolicyConsensusCoop,
				ConsensusRule:    ConsensusMajorityVote,
				TeamAggregation:  TeamAggregationSum,
			},
		}
	default:
		return RoomConfig{}
	}
}

// NormalizeRoomConfig validates and clamps a room mode, configuration JSON, maxPlayers, hostParticipates, and allowLateJoin.
func NormalizeRoomConfig(
	mode string,
	raw json.RawMessage,
	hostParticipates *bool,
	allowLateJoin *bool,
	maxPlayers int,
) (RoomConfig, bool, bool, int, error) {
	m := strings.TrimSpace(mode)
	if m != ModeSpeedRace && m != ModeOneVsOne && m != ModeLiveQuiz && m != ModeTeamCoop {
		return RoomConfig{}, false, false, 0, apperr.New(apperr.ErrGameModeNotFound, http.StatusBadRequest, map[string]any{"mode": mode})
	}

	cfg := defaultConfigForMode(m)
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return RoomConfig{}, false, false, 0, apperr.Validation(map[string]any{"field": "config", "reason": "invalid_json"})
		}
	}

	if cfg.Rules.NavigationMode == "" {
		cfg.Rules.NavigationMode = "sequential_locked"
	}
	if cfg.Rules.NavigationMode != "sequential_locked" {
		return RoomConfig{}, false, false, 0, apperr.Validation(map[string]any{
			"field":  "config.rules.navigationMode",
			"reason": "room_requires_sequential",
		})
	}

	if cfg.Rules.RevealTiming == "" {
		cfg.Rules.RevealTiming = "on_question_end"
	}
	if cfg.Rules.RevealTiming == "immediate" {
		return RoomConfig{}, false, false, 0, apperr.Validation(map[string]any{
			"field":  "config.rules.revealTiming",
			"reason": "multiplayer_disallows_immediate_reveal",
		})
	}
	if cfg.Rules.RevealTiming != "on_question_end" && cfg.Rules.RevealTiming != "on_game_end" {
		return RoomConfig{}, false, false, 0, apperr.Validation(map[string]any{
			"field":  "config.rules.revealTiming",
			"reason": "invalid_reveal_timing",
		})
	}

	if m == ModeLiveQuiz {
		if cfg.Rules.QuestionTimeLimitSec <= 0 {
			cfg.Rules.QuestionTimeLimitSec = 0
			cfg.Rules.SpeedBonusEnabled = false
		} else {
			cfg.Rules.QuestionTimeLimitSec = clampInt(cfg.Rules.QuestionTimeLimitSec, 5, 300)
		}
	} else {
		if cfg.Rules.QuestionTimeLimitSec <= 0 {
			cfg.Rules.QuestionTimeLimitSec = defaultConfigForMode(m).Rules.QuestionTimeLimitSec
		}
		cfg.Rules.QuestionTimeLimitSec = clampInt(cfg.Rules.QuestionTimeLimitSec, 5, 300)
	}

	cfg.Rules.MaxLives = clampInt(cfg.Rules.MaxLives, 0, 10)
	cfg.Rules.QuestionLimit = clampInt(cfg.Rules.QuestionLimit, 0, 200)
	cfg.Rules.SpeedBonusMax = clampInt(cfg.Rules.SpeedBonusMax, 0, 500)
	cfg.Rules.StreakStepBonus = clampInt(cfg.Rules.StreakStepBonus, 0, 200)
	cfg.Rules.NegativePenalty = clampInt(cfg.Rules.NegativePenalty, 0, 500)
	cfg.Rules.MinScore = clampInt(cfg.Rules.MinScore, -10000, 10000)
	if cfg.Rules.StreakMaxCap < 1 {
		cfg.Rules.StreakMaxCap = 1
	} else if cfg.Rules.StreakMaxCap > 20 {
		cfg.Rules.StreakMaxCap = 20
	}

	if m == ModeTeamCoop {
		if cfg.TeamConfig.TeamAnswerPolicy == "" {
			cfg.TeamConfig.TeamAnswerPolicy = TeamPolicyConsensusCoop
		}
		if cfg.TeamConfig.TeamAnswerPolicy != TeamPolicyConsensusCoop && cfg.TeamConfig.TeamAnswerPolicy != TeamPolicyAggregateBattle {
			return RoomConfig{}, false, false, 0, apperr.Validation(map[string]any{"field": "config.teamConfig.teamAnswerPolicy"})
		}
		if cfg.TeamConfig.ConsensusRule == "" {
			cfg.TeamConfig.ConsensusRule = ConsensusMajorityVote
		}
		if cfg.TeamConfig.ConsensusRule != ConsensusMajorityVote && cfg.TeamConfig.ConsensusRule != ConsensusCaptainLock {
			return RoomConfig{}, false, false, 0, apperr.Validation(map[string]any{"field": "config.teamConfig.consensusRule"})
		}
		if cfg.TeamConfig.TeamAggregation == "" {
			cfg.TeamConfig.TeamAggregation = TeamAggregationSum
		}
		if cfg.TeamConfig.TeamAggregation != TeamAggregationSum && cfg.TeamConfig.TeamAggregation != TeamAggregationAvg {
			return RoomConfig{}, false, false, 0, apperr.Validation(map[string]any{"field": "config.teamConfig.teamAggregation"})
		}
		cfg.TeamConfig.CoopTargetScore = clampInt(cfg.TeamConfig.CoopTargetScore, 0, 1000000)
		cfg.TeamConfig.CoopTargetAccuracy = clampInt(cfg.TeamConfig.CoopTargetAccuracy, 0, 100)
	}

	resolvedHostParticipates := m != ModeLiveQuiz
	if hostParticipates != nil {
		resolvedHostParticipates = *hostParticipates
	}

	resolvedAllowLateJoin := m == ModeSpeedRace || m == ModeLiveQuiz
	if allowLateJoin != nil {
		resolvedAllowLateJoin = *allowLateJoin
	}

	resolvedMaxPlayers := maxPlayers
	if resolvedMaxPlayers <= 0 {
		resolvedMaxPlayers = 50
	}
	resolvedMaxPlayers = clampInt(resolvedMaxPlayers, 2, 200)

	if m == ModeOneVsOne {
		resolvedMaxPlayers = 2
		resolvedAllowLateJoin = false
	}

	return cfg, resolvedHostParticipates, resolvedAllowLateJoin, resolvedMaxPlayers, nil
}

// SortLeaderboardEntries ranks players deterministically using Score DESC -> CorrectCount DESC -> TotalLatencyMs ASC -> Name ASC.
func SortLeaderboardEntries(entries []PublicLeaderboardEntry, forfeitedBy *uuid.UUID) {
	slices.SortStableFunc(entries, func(a, b PublicLeaderboardEntry) int {
		aForfeit := forfeitedBy != nil && a.MemberID == *forfeitedBy
		bForfeit := forfeitedBy != nil && b.MemberID == *forfeitedBy
		if aForfeit != bForfeit {
			if aForfeit {
				return 1
			}
			return -1
		}
		aElim := a.Status == "eliminated"
		bElim := b.Status == "eliminated"
		if aElim != bElim && forfeitedBy == nil {
			if aElim {
				return 1
			}
			return -1
		}
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		if a.CorrectCount != b.CorrectCount {
			if a.CorrectCount > b.CorrectCount {
				return -1
			}
			return 1
		}
		if a.TotalLatencyMs != b.TotalLatencyMs {
			if a.TotalLatencyMs < b.TotalLatencyMs {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.DisplayName), strings.ToLower(b.DisplayName))
	})
	for i := range entries {
		entries[i].Rank = i + 1
	}
}

// SortTeamLeaderboardEntries ranks teams deterministically by active survival -> Score DESC -> Streak DESC -> Name ASC.
func SortTeamLeaderboardEntries(entries []PublicTeamLeaderboardEntry) {
	slices.SortStableFunc(entries, func(a, b PublicTeamLeaderboardEntry) int {
		aElim := a.Status == TeamStatusEliminated
		bElim := b.Status == TeamStatusEliminated
		if aElim != bElim {
			if aElim {
				return 1
			}
			return -1
		}
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		if a.Streak != b.Streak {
			if a.Streak > b.Streak {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	for i := range entries {
		entries[i].Rank = i + 1
	}
}

func clampInt(v, minVal, maxVal int) int {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}
