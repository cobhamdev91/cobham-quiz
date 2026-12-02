package game

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/quizplay"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/security"
)

// GetSession retrieves active session progress from Redis hot cache (0 DB reads on warm non-expired hit), falling back to PostgreSQL.
func (s *Service) GetSession(ctx context.Context, caller *contracts.Principal, sessionID uuid.UUID, playerToken string) (PublicSessionSnapshot, error) {
	if err := rejectRoomScopedGuest(caller); err != nil {
		return PublicSessionSnapshot{}, err
	}
	now := s.clock.Now().UTC()
	state, fromCache, err := s.loadHotOrColdState(ctx, sessionID)
	if err != nil {
		return PublicSessionSnapshot{}, err
	}
	if err := authorizeSessionAccess(state, caller, playerToken); err != nil {
		return PublicSessionSnapshot{}, err
	}

	handler, ok := s.modes.Get(state.Mode)
	if !ok {
		return PublicSessionSnapshot{}, apperr.Internal(apperr.New(apperr.ErrGameModeNotFound, http.StatusInternalServerError, nil))
	}

	if !fromCache {
		s.cacheStateBestEffort(ctx, state)
	}

	if hasExpiredActiveDeadline(state, now) {
		updated, mutErr := s.reconcileExpiredDeadline(ctx, caller, sessionID, playerToken)
		if mutErr != nil {
			return PublicSessionSnapshot{}, mutErr
		}
		state = updated
		s.cacheStateBestEffort(ctx, state)
	}

	userFlags := s.ensureUserFlagsLoaded(ctx, state.Player.UserID)
	return s.toPublicSnapshot(state, handler, now, userFlags), nil
}

// GetResult returns complete summary, topic analytics, and ordered question reviews once the session is completed.
func (s *Service) GetResult(ctx context.Context, caller *contracts.Principal, sessionID uuid.UUID, playerToken string) (GameResultDetail, error) {
	if err := rejectRoomScopedGuest(caller); err != nil {
		return GameResultDetail{}, err
	}
	state, fromCache, err := s.loadHotOrColdState(ctx, sessionID)
	if err != nil {
		return GameResultDetail{}, err
	}
	if err := authorizeSessionAccess(state, caller, playerToken); err != nil {
		return GameResultDetail{}, err
	}
	handler, ok := s.modes.Get(state.Mode)
	if !ok {
		return GameResultDetail{}, apperr.Internal(apperr.New(apperr.ErrGameModeNotFound, http.StatusInternalServerError, nil))
	}

	now := s.clock.Now().UTC()
	if state.Status != SessionStatusCompleted && hasExpiredActiveDeadline(state, now) {
		state, err = s.reconcileExpiredDeadline(ctx, caller, sessionID, playerToken)
		if err != nil {
			return GameResultDetail{}, err
		}
		s.cacheStateBestEffort(ctx, state)
	} else if !fromCache {
		s.cacheStateBestEffort(ctx, state)
	}

	if state.Status != SessionStatusCompleted {
		return GameResultDetail{}, apperr.Conflict(apperr.ErrValidation, map[string]any{"reason": "session_not_completed"})
	}

	persisted, err := s.repo.GetResult(ctx, sessionID)
	if err != nil {
		if apperr.FromError(err).Code != apperr.ErrNotFound {
			return GameResultDetail{}, err
		}
		startedAt := derefTime(state.StartedAt, state.CreatedAt)
		endedAt := derefTime(state.EndedAt, now)
		sum, topics := ComputeResult(state.Mode, handler, state.Rules, startedAt, endedAt, state.Questions, state.Answers, state.Player)
		persisted = PersistedResult{Summary: sum, TopicBreakdown: topics}
	}

	userFlags := s.ensureUserFlagsLoaded(ctx, state.Player.UserID)
	return GameResultDetail{
		SessionID:       state.ID,
		QuizID:          state.QuizID,
		QuizTitle:       state.QuizTitle,
		Mode:            state.Mode,
		Rules:           state.Rules,
		Status:          state.Status,
		StartedAt:       state.StartedAt,
		EndedAt:         state.EndedAt,
		Summary:         persisted.Summary,
		TopicBreakdown:  persisted.TopicBreakdown,
		QuestionReviews: buildQuestionReviews(state, userFlags),
	}, nil
}

func buildQuestionReviews(state HotSessionState, userFlags map[uuid.UUID]bool) []QuestionReviewItem {
	answerByQ := make(map[uuid.UUID]PlayerAnswerRecord, len(state.Answers))
	for _, ans := range state.Answers {
		answerByQ[ans.SessionQuestionID] = ans
	}

	reviews := make([]QuestionReviewItem, 0, len(state.Questions))
	for _, q := range state.Questions {
		isFlagged := q.SourceQuestionID != nil && userFlags != nil && userFlags[*q.SourceQuestionID]
		item := QuestionReviewItem{
			SessionQuestionID: q.ID,
			SourceQuestionID:  q.SourceQuestionID,
			OrderIndex:        q.OrderIndex,
			TopicID:           q.TopicID,
			TopicTitle:        q.TopicTitle,
			Type:              q.Type,
			Content:           q.PublicContent,
			AnswerSchema:      q.AnswerSchema,
			Settings:          q.Settings,
			Explanation:       q.Explanation,
			IsFlagged:         isFlagged,
		}
		if ans, has := answerByQ[q.ID]; has {
			item.Answered = !ans.Skipped && !ans.TimedOut
			item.Skipped = ans.Skipped
			item.TimedOut = ans.TimedOut
			item.Submission = ans.Submission
			item.IsCorrect = ans.IsCorrect
			item.CorrectnessRatio = ans.CorrectnessRatio
			item.LatencyMs = ans.LatencyMs
			item.PointsAwarded = ans.PointsAwarded
			item.ScoreBreakdown = ans.ScoreBreakdown
		}
		reviews = append(reviews, item)
	}
	return reviews
}

func (s *Service) loadHotOrColdState(ctx context.Context, sessionID uuid.UUID) (HotSessionState, bool, error) {
	if state, ok, _ := s.cache.Get(ctx, sessionID); ok {
		return state, true, nil
	}
	state, err := s.repo.GetSession(ctx, sessionID)
	if err != nil {
		return HotSessionState{}, false, err
	}
	return state, false, nil
}

func (s *Service) ensureUserFlagsLoaded(ctx context.Context, userID *uuid.UUID) map[uuid.UUID]bool {
	if userID == nil || *userID == uuid.Nil {
		return nil
	}
	if cached, ok, _ := s.cache.GetUserFlags(ctx, *userID); ok {
		return cached
	}
	flags, err := s.repo.GetUserQuestionFlags(ctx, *userID)
	if err != nil {
		return nil
	}
	if err := s.cache.SetUserFlags(ctx, *userID, flags); err != nil {
		s.log.Warn("game set user flags cache failed", "user_id", userID.String(), "error", err)
	}
	return flags
}

func (s *Service) toPublicSnapshot(state HotSessionState, handler ModeHandler, now time.Time, userFlags map[uuid.UUID]bool) PublicSessionSnapshot {
	var caps ModeCapabilities
	if handler != nil {
		caps = handler.Descriptor().Capabilities
	}

	history := make([]AnsweredSummaryItem, 0, len(state.Answers))
	orderByQID := make(map[uuid.UUID]int, len(state.Questions))
	qByID := make(map[uuid.UUID]SessionQuestionSnapshot, len(state.Questions))
	for _, q := range state.Questions {
		orderByQID[q.ID] = q.OrderIndex
		qByID[q.ID] = q
	}
	answerByQID := make(map[uuid.UUID]PlayerAnswerRecord, len(state.Answers))
	for _, ans := range state.Answers {
		answerByQID[ans.SessionQuestionID] = ans
		history = append(history, AnsweredSummaryItem{
			SessionQuestionID: ans.SessionQuestionID,
			OrderIndex:        orderByQID[ans.SessionQuestionID],
			Skipped:           ans.Skipped,
			TimedOut:          ans.TimedOut,
			IsCorrect:         ans.IsCorrect,
			CorrectnessRatio:  ans.CorrectnessRatio,
			PointsAwarded:     ans.PointsAwarded,
		})
	}

	var (
		currPublic      *PublicQuestionDTO
		currFeedback    *CurrentQuestionFeedback
		allQuestions    []PublicQuestionDTO
		draftsOut       map[string]json.RawMessage
		checkedFeedback map[string]CurrentQuestionFeedback
		awaitingNext    bool
	)

	isLive := state.Status != SessionStatusCompleted && state.Status != SessionStatusCancelled
	hasMore := state.CurrentQuestionIndex+1 < len(state.Questions)

	if isLive && state.Rules.NavigationMode == NavFreeSheet {
		allQuestions, draftsOut, checkedFeedback, currPublic = buildFreeSheetProjection(state, qByID, userFlags)
	} else if isLive && state.CurrentQuestionIndex >= 0 && state.CurrentQuestionIndex < len(state.Questions) {
		currQ := state.Questions[state.CurrentQuestionIndex]
		dto := quizplay.BuildPublicQuestionDTO(currQ, userFlags)
		currPublic = &dto
		if ans, settled := answerByQID[currQ.ID]; settled {
			awaitingNext = true
			if state.Rules.ImmediateFeedback && !ans.Skipped && !ans.TimedOut {
				currFeedback = &CurrentQuestionFeedback{
					SessionQuestionID: currQ.ID,
					Evaluation: contracts.EvaluationResult{
						IsCorrect:        ans.IsCorrect,
						CorrectnessRatio: ans.CorrectnessRatio,
					},
					PointsAwarded:  ans.PointsAwarded,
					ScoreBreakdown: ans.ScoreBreakdown,
					AnswerSchema:   currQ.AnswerSchema,
					Explanation:    currQ.Explanation,
				}
			}
		}
	}

	return PublicSessionSnapshot{
		ID:                   state.ID,
		QuizID:               state.QuizID,
		QuizTitle:            state.QuizTitle,
		Mode:                 state.Mode,
		Rules:                state.Rules,
		Capabilities:         caps,
		Status:               state.Status,
		Version:              state.Version,
		CurrentQuestionIndex: state.CurrentQuestionIndex,
		TotalQuestions:       state.TotalQuestions,
		AwaitingNext:         awaitingNext,
		HasMoreQuestions:     hasMore,
		ServerNow:            now,
		StartedAt:            state.StartedAt,
		EndedAt:              state.EndedAt,
		QuestionStartedAt:    state.QuestionStartedAt,
		QuestionDeadlineAt:   state.QuestionDeadlineAt,
		SessionDeadlineAt:    state.SessionDeadlineAt,
		PausedRemainingMs:    state.PausedRemainingMs,
		Player: PublicPlayerState{
			ID:             state.Player.ID,
			DisplayName:    state.Player.DisplayName,
			Status:         state.Player.Status,
			RemainingLives: state.Player.RemainingLives,
			Score:          state.Player.Score,
			Streak:         state.Player.Streak,
			BestStreak:     state.Player.BestStreak,
			CorrectCount:   state.Player.CorrectCount,
			AnsweredCount:  state.Player.AnsweredCount,
			TotalLatencyMs: state.Player.TotalLatencyMs,
		},
		CurrentQuestion:         currPublic,
		CurrentQuestionFeedback: currFeedback,
		Questions:               allQuestions,
		Drafts:                  draftsOut,
		CheckedFeedback:         checkedFeedback,
		AnsweredHistory:         history,
	}
}

func buildFreeSheetProjection(
	state HotSessionState,
	qByID map[uuid.UUID]SessionQuestionSnapshot,
	userFlags map[uuid.UUID]bool,
) ([]PublicQuestionDTO, map[string]json.RawMessage, map[string]CurrentQuestionFeedback, *PublicQuestionDTO) {
	allQuestions := make([]PublicQuestionDTO, 0, len(state.Questions))
	for _, q := range state.Questions {
		allQuestions = append(allQuestions, quizplay.BuildPublicQuestionDTO(q, userFlags))
	}

	var draftsOut map[string]json.RawMessage
	if len(state.FreeSheetDrafts) > 0 {
		draftsOut = make(map[string]json.RawMessage, len(state.FreeSheetDrafts))
		for k, v := range state.FreeSheetDrafts {
			draftsOut[k] = slices.Clone(v)
		}
	}

	var checkedFeedback map[string]CurrentQuestionFeedback
	if state.Rules.ImmediateFeedback && len(state.Answers) > 0 {
		checkedFeedback = make(map[string]CurrentQuestionFeedback, len(state.Answers))
		for _, ans := range state.Answers {
			if ans.Skipped || ans.TimedOut {
				continue
			}
			if q, ok := qByID[ans.SessionQuestionID]; ok {
				checkedFeedback[q.ID.String()] = CurrentQuestionFeedback{
					SessionQuestionID: q.ID,
					Evaluation: contracts.EvaluationResult{
						IsCorrect:        ans.IsCorrect,
						CorrectnessRatio: ans.CorrectnessRatio,
					},
					PointsAwarded:  ans.PointsAwarded,
					ScoreBreakdown: ans.ScoreBreakdown,
					AnswerSchema:   q.AnswerSchema,
					Explanation:    q.Explanation,
				}
			}
		}
	}

	var currPublic *PublicQuestionDTO
	if state.CurrentQuestionIndex >= 0 && state.CurrentQuestionIndex < len(allQuestions) {
		qCopy := allQuestions[state.CurrentQuestionIndex]
		currPublic = &qCopy
	}
	return allQuestions, draftsOut, checkedFeedback, currPublic
}

func authorizeSessionAccess(state HotSessionState, caller *contracts.Principal, playerToken string) error {
	if state.Player.UserID != nil {
		if caller == nil || caller.IsGuestPrincipal() || caller.UserID != *state.Player.UserID {
			return apperr.Forbidden(apperr.ErrForbidden, map[string]any{"resource": "session"})
		}
		return nil
	}
	if state.Player.PlayerTokenHash == "" {
		return apperr.Forbidden(apperr.ErrForbidden, map[string]any{"resource": "session"})
	}
	trimmed := strings.TrimSpace(playerToken)
	if trimmed == "" {
		return apperr.Forbidden(apperr.ErrForbidden, map[string]any{"resource": "session"})
	}
	gotHash := security.HashToken(trimmed)
	if subtle.ConstantTimeCompare([]byte(gotHash), []byte(state.Player.PlayerTokenHash)) != 1 {
		return apperr.Forbidden(apperr.ErrForbidden, map[string]any{"resource": "session"})
	}
	return nil
}

func resolveDisplayName(caller *contracts.Principal, explicit string) string {
	trimmed := strings.TrimSpace(explicit)
	if trimmed != "" {
		return trimmed
	}
	if caller != nil {
		if strings.TrimSpace(caller.GuestName) != "" {
			return strings.TrimSpace(caller.GuestName)
		}
		if strings.TrimSpace(caller.Username) != "" {
			return strings.TrimSpace(caller.Username)
		}
	}
	return "Player"
}

func derefTime(ptr *time.Time, fallback time.Time) time.Time {
	if ptr != nil {
		return *ptr
	}
	return fallback
}
