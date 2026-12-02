package game

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/quizplay"
)

// PutDraft saves or updates an editable free-sheet submission without revealing correctness or advancing state.
func (s *Service) PutDraft(
	ctx context.Context,
	caller *contracts.Principal,
	sessionID uuid.UUID,
	playerToken string,
	input PutDraftInput,
) (PublicSessionSnapshot, error) {
	if err := rejectRoomScopedGuest(caller); err != nil {
		return PublicSessionSnapshot{}, err
	}
	if input.SessionQuestionID == uuid.Nil {
		return PublicSessionSnapshot{}, apperr.Validation(map[string]any{"field": "sessionQuestionId", "reason": "required"})
	}
	trimmedSub := bytes.TrimSpace(input.Submission)
	if len(trimmedSub) == 0 {
		return PublicSessionSnapshot{}, apperr.Validation(map[string]any{"field": "submission", "reason": "required"})
	}

	var (
		postCommitErr error
		shouldCache   bool
	)

	updatedState, err := s.repo.MutateSession(ctx, sessionID, func(_ context.Context, state *HotSessionState) (MutationChanges, error) {
		if err := authorizeSessionAccess(*state, caller, playerToken); err != nil {
			return MutationChanges{}, err
		}
		handler, ok := s.modes.Get(state.Mode)
		if !ok {
			return MutationChanges{}, apperr.Internal(apperr.New(apperr.ErrGameModeNotFound, http.StatusInternalServerError, nil))
		}
		if state.Rules.NavigationMode != NavFreeSheet {
			return MutationChanges{}, apperr.Validation(map[string]any{"field": "navigationMode", "reason": "requires_free_sheet"})
		}
		if err := ensureActiveSessionPlayable(*state); err != nil {
			return MutationChanges{}, err
		}

		now := s.clock.Now().UTC()
		if state.SessionDeadlineAt != nil && now.After(state.SessionDeadlineAt.Add(submissionGrace)) {
			shouldCache = true
			postCommitErr = apperr.Conflict(apperr.ErrSessionCompleted, map[string]any{"sessionId": state.ID.String()})
			return finalizeSessionChangesInPlace(state, handler, s.engine, s.scoring, *state.SessionDeadlineAt), nil
		}

		targetQ, foundQ := findQuestionByID(state.Questions, input.SessionQuestionID)
		if !foundQ {
			return MutationChanges{}, apperr.NotFound(map[string]any{"resource": "session_question"})
		}
		if _, locked := findAnswerForQuestion(state.Answers, targetQ.ID); locked {
			return MutationChanges{}, apperr.Conflict(apperr.ErrConflict, map[string]any{
				"reason":            "question_already_locked",
				"sessionQuestionId": targetQ.ID.String(),
			})
		}

		if bytes.Equal(trimmedSub, []byte("null")) {
			delete(state.FreeSheetDrafts, targetQ.ID.String())
		} else {
			if _, err := s.engine.Evaluate(targetQ.Type, targetQ.AnswerSchema, targetQ.Settings, trimmedSub); err != nil {
				return MutationChanges{}, err
			}
			if state.FreeSheetDrafts == nil {
				state.FreeSheetDrafts = make(map[string]json.RawMessage)
			}
			state.FreeSheetDrafts[targetQ.ID.String()] = slices.Clone(trimmedSub)
		}

		shouldCache = true
		return MutationChanges{StateChanged: true}, nil
	})
	if err != nil {
		return PublicSessionSnapshot{}, err
	}

	if shouldCache {
		s.cacheStateBestEffort(ctx, updatedState)
	}
	if postCommitErr != nil {
		return PublicSessionSnapshot{}, postCommitErr
	}

	handler, _ := s.modes.Get(updatedState.Mode)
	return s.toPublicSnapshot(updatedState, handler, s.clock.Now().UTC(), s.ensureUserFlagsLoaded(ctx, updatedState.Player.UserID)), nil
}

// SubmitAnswer grades the current question idempotently, computes scoring deltas, updates progress, and advances state.
func (s *Service) SubmitAnswer(
	ctx context.Context,
	caller *contracts.Principal,
	sessionID uuid.UUID,
	playerToken string,
	input SubmitAnswerInput,
) (SubmitAnswerOutcome, error) {
	if err := rejectRoomScopedGuest(caller); err != nil {
		return SubmitAnswerOutcome{}, err
	}
	if input.SessionQuestionID == uuid.Nil {
		return SubmitAnswerOutcome{}, apperr.Validation(map[string]any{"field": "sessionQuestionId", "reason": "required"})
	}
	trimmedSub := bytes.TrimSpace(input.Submission)
	if len(trimmedSub) == 0 {
		return SubmitAnswerOutcome{}, apperr.Validation(map[string]any{"field": "submission", "reason": "required"})
	}

	idempKey := strings.TrimSpace(input.IdempotencyKey)
	if idempKey == "" {
		idempKey = "q:" + input.SessionQuestionID.String()
	}

	var (
		outcome       SubmitAnswerOutcome
		postCommitErr error
		shouldCache   bool
	)

	updatedState, err := s.repo.MutateSession(ctx, sessionID, func(_ context.Context, state *HotSessionState) (MutationChanges, error) {
		if err := authorizeSessionAccess(*state, caller, playerToken); err != nil {
			return MutationChanges{}, err
		}
		handler, ok := s.modes.Get(state.Mode)
		if !ok {
			return MutationChanges{}, apperr.Internal(apperr.New(apperr.ErrGameModeNotFound, http.StatusInternalServerError, nil))
		}

		if existing, found := findAnswerByKey(state.Answers, idempKey); found && !existing.TimedOut && !existing.Skipped {
			if existing.SessionQuestionID != input.SessionQuestionID {
				return MutationChanges{}, apperr.Conflict(apperr.ErrConflict, map[string]any{
					"reason":            "idempotency_key_question_mismatch",
					"sessionQuestionId": input.SessionQuestionID.String(),
				})
			}
			outcome = buildReplayOutcome(*state, existing, s.toPublicSnapshot(*state, handler, s.clock.Now().UTC(), nil))
			return MutationChanges{}, nil
		}

		if err := ensureActiveSessionPlayable(*state); err != nil {
			return MutationChanges{}, err
		}

		now := s.clock.Now().UTC()
		if state.SessionDeadlineAt != nil && now.After(state.SessionDeadlineAt.Add(submissionGrace)) {
			shouldCache = true
			postCommitErr = apperr.Conflict(apperr.ErrSessionCompleted, map[string]any{"sessionId": state.ID.String()})
			return finalizeSessionChangesInPlace(state, handler, s.engine, s.scoring, *state.SessionDeadlineAt), nil
		}

		currQ, err := selectTargetQuestion(*state, input.SessionQuestionID)
		if err != nil {
			return MutationChanges{}, err
		}
		if _, alreadyAnswered := findAnswerForQuestion(state.Answers, currQ.ID); alreadyAnswered {
			return MutationChanges{}, apperr.Conflict(apperr.ErrQuestionExpired, map[string]any{
				"sessionQuestionId": currQ.ID.String(),
				"reason":            "already_answered",
			})
		}

		if state.QuestionDeadlineAt != nil && now.After(state.QuestionDeadlineAt.Add(submissionGrace)) {
			changes := recordTimeoutAndAdvanceInPlace(state, handler, currQ, now)
			shouldCache = true
			postCommitErr = apperr.Conflict(apperr.ErrQuestionExpired, map[string]any{
				"sessionQuestionId": currQ.ID.String(),
				"sessionStatus":     state.Status,
				"nextQuestionIndex": state.CurrentQuestionIndex,
			})
			return changes, nil
		}

		eval, err := s.engine.Evaluate(currQ.Type, currQ.AnswerSchema, currQ.Settings, trimmedSub)
		if err != nil {
			return MutationChanges{}, err
		}

		changes, newAns := s.applyEvaluatedAnswerInPlace(state, handler, currQ, idempKey, trimmedSub, eval, now)
		shouldCache = true
		outcome = SubmitAnswerOutcome{
			IdempotentReplay:  false,
			SessionQuestionID: currQ.ID,
			PointsAwarded:     newAns.PointsAwarded,
			ScoreBreakdown:    newAns.ScoreBreakdown,
			Session:           s.toPublicSnapshot(*state, handler, now, nil),
		}
		if state.Rules.ImmediateFeedback {
			evalCopy := eval
			outcome.Evaluation = &evalCopy
			outcome.AnswerSchema = currQ.AnswerSchema
			outcome.Explanation = currQ.Explanation
		}
		return changes, nil
	})
	if err != nil {
		return SubmitAnswerOutcome{}, err
	}

	if shouldCache {
		s.cacheStateBestEffort(ctx, updatedState)
	}
	if postCommitErr != nil {
		return SubmitAnswerOutcome{}, postCommitErr
	}

	handler, _ := s.modes.Get(updatedState.Mode)
	outcome.Session = s.toPublicSnapshot(updatedState, handler, s.clock.Now().UTC(), s.ensureUserFlagsLoaded(ctx, updatedState.Player.UserID))
	return outcome, nil
}

// NextOrSkip advances past an already-answered question (ImmediateFeedback mode) or permanently skips an unanswered question.
func (s *Service) NextOrSkip(
	ctx context.Context,
	caller *contracts.Principal,
	sessionID uuid.UUID,
	playerToken string,
	skip bool,
) (PublicSessionSnapshot, error) {
	if err := rejectRoomScopedGuest(caller); err != nil {
		return PublicSessionSnapshot{}, err
	}
	var postCommitErr error

	updatedState, err := s.repo.MutateSession(ctx, sessionID, func(_ context.Context, state *HotSessionState) (MutationChanges, error) {
		if err := authorizeSessionAccess(*state, caller, playerToken); err != nil {
			return MutationChanges{}, err
		}
		handler, ok := s.modes.Get(state.Mode)
		if !ok {
			return MutationChanges{}, apperr.Internal(apperr.New(apperr.ErrGameModeNotFound, http.StatusInternalServerError, nil))
		}
		if err := ensureActiveSessionPlayable(*state); err != nil {
			return MutationChanges{}, err
		}

		now := s.clock.Now().UTC()
		if state.SessionDeadlineAt != nil && now.After(state.SessionDeadlineAt.Add(submissionGrace)) {
			postCommitErr = apperr.Conflict(apperr.ErrSessionCompleted, map[string]any{"sessionId": state.ID.String()})
			return finalizeSessionChangesInPlace(state, handler, s.engine, s.scoring, *state.SessionDeadlineAt), nil
		}

		if state.CurrentQuestionIndex < 0 || state.CurrentQuestionIndex >= len(state.Questions) {
			return finalizeSessionChangesInPlace(state, handler, s.engine, s.scoring, now), nil
		}

		currQ := state.Questions[state.CurrentQuestionIndex]
		if _, settled := findAnswerForQuestion(state.Answers, currQ.ID); settled {
			sum, topics := advanceOrCompleteInPlace(state, handler, now)
			return MutationChanges{
				StateChanged:   true,
				ResultSummary:  sum,
				TopicBreakdown: topics,
				EndedAt:        state.EndedAt,
			}, nil
		}

		if !skip {
			return MutationChanges{}, apperr.Validation(map[string]any{"field": "skip", "reason": "answer_or_skip_required"})
		}
		if !state.Rules.AllowSkip {
			return MutationChanges{}, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"feature": "skip"})
		}

		if state.QuestionDeadlineAt != nil && now.After(state.QuestionDeadlineAt.Add(submissionGrace)) {
			return recordTimeoutAndAdvanceInPlace(state, handler, currQ, now), nil
		}

		state.Player.Streak = 0
		skipAns := PlayerAnswerRecord{
			ID:                uuid.New(),
			SessionID:         state.ID,
			SessionQuestionID: currQ.ID,
			SessionPlayerID:   state.Player.ID,
			IdempotencyKey:    "skip:" + currQ.ID.String(),
			Submission:        []byte("{}"),
			IsCorrect:         false,
			CorrectnessRatio:  0,
			LatencyMs:         0,
			PointsAwarded:     0,
			Skipped:           true,
			AnsweredAt:        now,
		}
		state.Answers = append(state.Answers, skipAns)

		sum, topics, dead := applySurvivalLifeLossInPlace(state, handler, now)
		if !dead {
			sum, topics = advanceOrCompleteInPlace(state, handler, now)
		}
		return MutationChanges{
			StateChanged:   true,
			NewAnswer:      &skipAns,
			ResultSummary:  sum,
			TopicBreakdown: topics,
			EndedAt:        state.EndedAt,
		}, nil
	})
	if err != nil {
		return PublicSessionSnapshot{}, err
	}

	s.cacheStateBestEffort(ctx, updatedState)
	if postCommitErr != nil {
		return PublicSessionSnapshot{}, postCommitErr
	}

	handler, _ := s.modes.Get(updatedState.Mode)
	return s.toPublicSnapshot(updatedState, handler, s.clock.Now().UTC(), s.ensureUserFlagsLoaded(ctx, updatedState.Player.UserID)), nil
}

func ensureActiveSessionPlayable(state HotSessionState) error {
	if state.Player.Status == "eliminated" {
		return apperr.Conflict(apperr.ErrPlayerEliminated, nil)
	}
	if state.Status == SessionStatusCompleted || state.Status == SessionStatusCancelled {
		return apperr.Conflict(apperr.ErrSessionCompleted, nil)
	}
	if state.Status == SessionStatusPaused {
		return apperr.Conflict(apperr.ErrSessionPaused, nil)
	}
	return nil
}

func selectTargetQuestion(state HotSessionState, questionID uuid.UUID) (SessionQuestionSnapshot, error) {
	if state.Rules.NavigationMode == NavFreeSheet {
		currQ, found := findQuestionByID(state.Questions, questionID)
		if !found {
			return SessionQuestionSnapshot{}, apperr.NotFound(map[string]any{"resource": "session_question"})
		}
		return currQ, nil
	}
	if state.CurrentQuestionIndex < 0 || state.CurrentQuestionIndex >= len(state.Questions) {
		return SessionQuestionSnapshot{}, apperr.Conflict(apperr.ErrSessionCompleted, nil)
	}
	currQ := state.Questions[state.CurrentQuestionIndex]
	if questionID != currQ.ID {
		return SessionQuestionSnapshot{}, apperr.Conflict(apperr.ErrQuestionExpired, map[string]any{
			"sessionQuestionId": questionID.String(),
		})
	}
	return currQ, nil
}

func (s *Service) applyEvaluatedAnswerInPlace(
	state *HotSessionState,
	handler ModeHandler,
	currQ SessionQuestionSnapshot,
	idempKey string,
	trimmedSub []byte,
	eval contracts.EvaluationResult,
	now time.Time,
) (MutationChanges, PlayerAnswerRecord) {
	speedWindowMs := handler.SpeedWindow(state.Rules, currQ.Settings).Milliseconds()
	latencyMs := quizplay.ComputeClampedLatencyMs(state.QuestionStartedAt, now, speedWindowMs)

	scoreOut := s.scoring.Evaluate(ScoreInput{
		Settings:      currQ.Settings,
		Evaluation:    eval,
		Rules:         state.Rules,
		SpeedWindowMs: speedWindowMs,
		LatencyMs:     latencyMs,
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
	state.Player.TotalLatencyMs += latencyMs

	newAns := PlayerAnswerRecord{
		ID:                uuid.New(),
		SessionID:         state.ID,
		SessionQuestionID: currQ.ID,
		SessionPlayerID:   state.Player.ID,
		IdempotencyKey:    idempKey,
		Submission:        slices.Clone(trimmedSub),
		IsCorrect:         eval.IsCorrect,
		CorrectnessRatio:  eval.CorrectnessRatio,
		LatencyMs:         int(latencyMs),
		PointsAwarded:     scoreOut.TotalDelta,
		ScoreBreakdown:    scoreOut.Breakdown,
		AnsweredAt:        now,
	}
	state.Answers = append(state.Answers, newAns)
	delete(state.FreeSheetDrafts, currQ.ID.String())

	changes := MutationChanges{
		StateChanged: true,
		NewAnswer:    &newAns,
	}
	if state.Player.UserID != nil && currQ.SourceQuestionID != nil {
		status := ProgressStatusWrong
		if eval.IsCorrect {
			status = ProgressStatusMastered
		}
		changes.ProgressUserID = state.Player.UserID
		changes.ProgressQuestionID = currQ.SourceQuestionID
		changes.ProgressStatus = status
	}

	eliminated := false
	if !eval.IsCorrect {
		if elimSum, elimTopics, dead := applySurvivalLifeLossInPlace(state, handler, now); dead {
			eliminated = true
			changes.ResultSummary = elimSum
			changes.TopicBreakdown = elimTopics
			changes.EndedAt = state.EndedAt
		}
	}

	if !eliminated && state.Rules.NavigationMode != NavFreeSheet {
		if state.Rules.ImmediateFeedback {
			state.QuestionDeadlineAt = nil
		} else {
			sum, topics := advanceOrCompleteInPlace(state, handler, now)
			if sum != nil {
				changes.ResultSummary = sum
				changes.TopicBreakdown = topics
				changes.EndedAt = state.EndedAt
			}
		}
	}
	return changes, newAns
}

func applySurvivalLifeLossInPlace(state *HotSessionState, handler ModeHandler, now time.Time) (*GameResultSummary, []TopicBreakdownItem, bool) {
	if state.Rules.MaxLives <= 0 {
		return nil, nil, false
	}
	if state.Player.RemainingLives > 0 {
		state.Player.RemainingLives--
	}
	if state.Player.RemainingLives <= 0 {
		state.Player.RemainingLives = 0
		state.Player.Status = "eliminated"
		sum, topics := completeSessionInPlace(state, handler, now)
		return &sum, topics, true
	}
	return nil, nil, false
}

func buildReplayOutcome(state HotSessionState, ans PlayerAnswerRecord, snap PublicSessionSnapshot) SubmitAnswerOutcome {
	out := SubmitAnswerOutcome{
		IdempotentReplay:  true,
		SessionQuestionID: ans.SessionQuestionID,
		PointsAwarded:     ans.PointsAwarded,
		ScoreBreakdown:    ans.ScoreBreakdown,
		Session:           snap,
	}
	if state.Rules.ImmediateFeedback {
		out.Evaluation = &contracts.EvaluationResult{
			IsCorrect:        ans.IsCorrect,
			CorrectnessRatio: ans.CorrectnessRatio,
		}
		for _, q := range state.Questions {
			if q.ID == ans.SessionQuestionID {
				out.AnswerSchema = q.AnswerSchema
				out.Explanation = q.Explanation
				break
			}
		}
	}
	return out
}

func findQuestionByID(questions []SessionQuestionSnapshot, qID uuid.UUID) (SessionQuestionSnapshot, bool) {
	for _, q := range questions {
		if q.ID == qID {
			return q, true
		}
	}
	return SessionQuestionSnapshot{}, false
}

func findAnswerByKey(answers []PlayerAnswerRecord, key string) (PlayerAnswerRecord, bool) {
	for _, a := range answers {
		if a.IdempotencyKey == key {
			return a, true
		}
	}
	return PlayerAnswerRecord{}, false
}

func findAnswerForQuestion(answers []PlayerAnswerRecord, qID uuid.UUID) (PlayerAnswerRecord, bool) {
	for _, a := range answers {
		if a.SessionQuestionID == qID {
			return a, true
		}
	}
	return PlayerAnswerRecord{}, false
}
