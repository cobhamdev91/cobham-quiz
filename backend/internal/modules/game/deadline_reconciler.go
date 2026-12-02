package game

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

func (s *Service) reconcileExpiredDeadline(ctx context.Context, caller *contracts.Principal, sessionID uuid.UUID, playerToken string) (HotSessionState, error) {
	return s.repo.MutateSession(ctx, sessionID, func(_ context.Context, state *HotSessionState) (MutationChanges, error) {
		if err := authorizeSessionAccess(*state, caller, playerToken); err != nil {
			return MutationChanges{}, err
		}
		if state.Status != SessionStatusInProgress {
			return MutationChanges{}, nil
		}
		handler, ok := s.modes.Get(state.Mode)
		if !ok {
			return MutationChanges{}, apperr.Internal(apperr.New(apperr.ErrGameModeNotFound, http.StatusInternalServerError, nil))
		}
		now := s.clock.Now().UTC()
		if state.SessionDeadlineAt != nil && now.After(state.SessionDeadlineAt.Add(submissionGrace)) {
			return finalizeSessionChangesInPlace(state, handler, s.engine, s.scoring, *state.SessionDeadlineAt), nil
		}
		if state.QuestionDeadlineAt != nil && now.After(state.QuestionDeadlineAt.Add(submissionGrace)) &&
			state.CurrentQuestionIndex >= 0 && state.CurrentQuestionIndex < len(state.Questions) {
			currQ := state.Questions[state.CurrentQuestionIndex]
			if _, settled := findAnswerForQuestion(state.Answers, currQ.ID); !settled {
				return recordTimeoutAndAdvanceInPlace(state, handler, currQ, now), nil
			}
		}
		return MutationChanges{}, nil
	})
}

func hasExpiredActiveDeadline(state HotSessionState, now time.Time) bool {
	if state.Status != SessionStatusInProgress {
		return false
	}
	if state.SessionDeadlineAt != nil && now.After(state.SessionDeadlineAt.Add(submissionGrace)) {
		return true
	}
	if state.QuestionDeadlineAt != nil && now.After(state.QuestionDeadlineAt.Add(submissionGrace)) {
		return true
	}
	return false
}

func recordTimeoutAndAdvanceInPlace(state *HotSessionState, handler ModeHandler, currQ SessionQuestionSnapshot, now time.Time) MutationChanges {
	state.Player.Streak = 0
	timeoutAns := PlayerAnswerRecord{
		ID:                uuid.New(),
		SessionID:         state.ID,
		SessionQuestionID: currQ.ID,
		SessionPlayerID:   state.Player.ID,
		IdempotencyKey:    "timeout:" + currQ.ID.String(),
		Submission:        []byte("{}"),
		IsCorrect:         false,
		CorrectnessRatio:  0,
		LatencyMs:         0,
		PointsAwarded:     0,
		TimedOut:          true,
		AnsweredAt:        now,
	}
	state.Answers = append(state.Answers, timeoutAns)
	sum, topics, dead := applySurvivalLifeLossInPlace(state, handler, now)
	if !dead {
		sum, topics = advanceOrCompleteInPlace(state, handler, now)
	}
	return MutationChanges{
		StateChanged:   true,
		NewAnswer:      &timeoutAns,
		ResultSummary:  sum,
		TopicBreakdown: topics,
		EndedAt:        state.EndedAt,
	}
}

func finalizeSessionChangesInPlace(
	state *HotSessionState,
	handler ModeHandler,
	engine contracts.QuestionEngine,
	scoring *ScoringPipeline,
	endedAt time.Time,
) MutationChanges {
	var (
		newAnswers      []PlayerAnswerRecord
		progressUpdates []ProgressMutation
	)

	if state.Rules.NavigationMode == NavFreeSheet && len(state.FreeSheetDrafts) > 0 {
		settled := make(map[uuid.UUID]bool, len(state.Answers))
		for _, a := range state.Answers {
			settled[a.SessionQuestionID] = true
		}

		for _, q := range state.Questions {
			if settled[q.ID] {
				continue
			}
			rawSub, ok := state.FreeSheetDrafts[q.ID.String()]
			if !ok {
				continue
			}
			trimmedSub := bytes.TrimSpace(rawSub)
			if len(trimmedSub) == 0 || bytes.Equal(trimmedSub, []byte("null")) {
				continue
			}
			eval, err := engine.Evaluate(q.Type, q.AnswerSchema, q.Settings, trimmedSub)
			if err != nil {
				continue
			}

			scoreOut := scoring.Evaluate(ScoreInput{
				Settings:      q.Settings,
				Evaluation:    eval,
				Rules:         state.Rules,
				SpeedWindowMs: 0,
				LatencyMs:     0,
				CurrentScore:  state.Player.Score,
				CurrentStreak: state.Player.Streak,
			})

			state.Player.Score += scoreOut.TotalDelta
			if state.Player.Score < state.Rules.MinScore {
				state.Player.Score = state.Rules.MinScore
			}
			state.Player.Streak = scoreOut.NewStreak
			if state.Player.Streak > state.Player.BestStreak {
				state.Player.BestStreak = state.Player.Streak
			}
			state.Player.AnsweredCount++
			if eval.IsCorrect {
				state.Player.CorrectCount++
			}

			ans := PlayerAnswerRecord{
				ID:                uuid.New(),
				SessionID:         state.ID,
				SessionQuestionID: q.ID,
				SessionPlayerID:   state.Player.ID,
				IdempotencyKey:    "freesheet:" + q.ID.String(),
				Submission:        slices.Clone(trimmedSub),
				IsCorrect:         eval.IsCorrect,
				CorrectnessRatio:  eval.CorrectnessRatio,
				LatencyMs:         0,
				PointsAwarded:     scoreOut.TotalDelta,
				ScoreBreakdown:    scoreOut.Breakdown,
				AnsweredAt:        endedAt,
			}
			state.Answers = append(state.Answers, ans)
			newAnswers = append(newAnswers, ans)
			delete(state.FreeSheetDrafts, q.ID.String())

			if state.Player.UserID != nil && q.SourceQuestionID != nil {
				pStatus := ProgressStatusWrong
				if eval.IsCorrect {
					pStatus = ProgressStatusMastered
				}
				progressUpdates = append(progressUpdates, ProgressMutation{
					UserID:     *state.Player.UserID,
					QuestionID: *q.SourceQuestionID,
					Status:     pStatus,
					AnsweredAt: endedAt,
				})
			}
		}
	}

	sum, topics := completeSessionInPlace(state, handler, endedAt)
	return MutationChanges{
		StateChanged:    true,
		NewAnswers:      newAnswers,
		ProgressUpdates: progressUpdates,
		ResultSummary:   &sum,
		TopicBreakdown:  topics,
		EndedAt:         state.EndedAt,
	}
}

func advanceOrCompleteInPlace(state *HotSessionState, handler ModeHandler, now time.Time) (*GameResultSummary, []TopicBreakdownItem) {
	nextIdx := state.CurrentQuestionIndex + 1
	if nextIdx >= len(state.Questions) {
		sum, topics := completeSessionInPlace(state, handler, now)
		return &sum, topics
	}
	state.CurrentQuestionIndex = nextIdx
	state.QuestionStartedAt = &now
	if qDur := handler.QuestionDuration(state.Rules, state.Questions[nextIdx].Settings); qDur > 0 {
		dead := now.Add(qDur)
		state.QuestionDeadlineAt = &dead
	} else {
		state.QuestionDeadlineAt = nil
	}
	return nil, nil
}

func completeSessionInPlace(state *HotSessionState, handler ModeHandler, endedAt time.Time) (GameResultSummary, []TopicBreakdownItem) {
	state.Status = SessionStatusCompleted
	state.EndedAt = &endedAt
	state.QuestionDeadlineAt = nil
	state.SessionDeadlineAt = nil
	state.PausedRemainingMs = 0
	startedAt := derefTime(state.StartedAt, state.CreatedAt)
	return ComputeResult(state.Mode, handler, state.Rules, startedAt, endedAt, state.Questions, state.Answers, state.Player)
}
