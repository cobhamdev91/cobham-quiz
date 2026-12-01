package game

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"math/big"
	mrand "math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

const submissionGrace = 1000 * time.Millisecond

// Service orchestrates server-authoritative game sessions, mode/scoring execution, hot caching, and analytics.
type Service struct {
	repo    Repository
	cache   HotStateStore
	modes   *ModeRegistry
	scoring *ScoringPipeline
	engine  contracts.QuestionEngine
	policy  contracts.PolicyProvider
	clock   clock.Clock
}

// NewService constructs a game Service wired with its domain registries and storage/cache ports.
func NewService(
	repo Repository,
	cache HotStateStore,
	modes *ModeRegistry,
	scoring *ScoringPipeline,
	engine contracts.QuestionEngine,
	policy contracts.PolicyProvider,
	clk clock.Clock,
) *Service {
	if cache == nil {
		cache = NewRedisHotStateCache(nil)
	}
	if modes == nil {
		modes = NewDefaultModeRegistry()
	}
	if scoring == nil {
		scoring = NewDefaultScoringPipeline()
	}
	if clk == nil {
		clk = clock.RealClock{}
	}
	return &Service{
		repo:    repo,
		cache:   cache,
		modes:   modes,
		scoring: scoring,
		engine:  engine,
		policy:  policy,
		clock:   clk,
	}
}

// ListModes returns all registered game mode descriptors and normalized defaults.
func (s *Service) ListModes() []ModeDescriptor {
	return s.modes.List()
}

// CreateSession initializes an immutable session snapshot in PostgreSQL and caches hot state in Redis.
func (s *Service) CreateSession(ctx context.Context, caller *contracts.Principal, input CreateSessionInput) (CreateSessionResponse, error) {
	if input.QuizID == uuid.Nil {
		return CreateSessionResponse{}, apperr.Validation(map[string]any{"field": "quizId", "reason": "required"})
	}
	modeID := strings.TrimSpace(input.Mode)
	handler, ok := s.modes.Get(modeID)
	if !ok {
		return CreateSessionResponse{}, apperr.New(apperr.ErrGameModeNotFound, http.StatusBadRequest, map[string]any{"mode": modeID})
	}

	regUserID := registeredUserID(caller)
	var (
		playerToken     string
		playerTokenHash string
		guestID         *uuid.UUID
	)

	if regUserID != nil {
		if caller.Role != contracts.RoleAdmin && !caller.Capabilities[contracts.CapPlayPublicSolo] {
			return CreateSessionResponse{}, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"requiredCapability": contracts.CapPlayPublicSolo})
		}
	} else {
		policy, err := s.policy.Capabilities(ctx)
		if err != nil {
			return CreateSessionResponse{}, err
		}
		if !policy.AllowAnonymousSolo {
			return CreateSessionResponse{}, apperr.Forbidden(apperr.ErrAnonymousSoloDisabled, nil)
		}
		if caller != nil && caller.IsGuest && caller.UserID != uuid.Nil {
			gid := caller.UserID
			guestID = &gid
		}
		tok, hash, err := generatePlayerSecret()
		if err != nil {
			return CreateSessionResponse{}, apperr.Internal(err)
		}
		playerToken = tok
		playerTokenHash = hash
	}

	rules, err := handler.NormalizeRules(input.Rules, caller)
	if err != nil {
		return CreateSessionResponse{}, err
	}

	src, err := s.repo.LoadQuizSource(ctx, input.QuizID, regUserID)
	if err != nil {
		return CreateSessionResponse{}, err
	}
	if err := ensureQuizPlayable(src, caller, regUserID); err != nil {
		return CreateSessionResponse{}, err
	}

	candidates := filterQuizQuestions(src.Questions, src.Progress, rules)
	if len(candidates) == 0 {
		return CreateSessionResponse{}, apperr.New(apperr.ErrNoMatchingQuestions, http.StatusBadRequest, nil)
	}

	seed := cryptoSeed()
	if rules.ShuffleQuestions && len(candidates) > 1 {
		shuffleQuestions(candidates, seed)
	}
	if rules.QuestionLimit > 0 && rules.QuestionLimit < len(candidates) {
		candidates = candidates[:rules.QuestionLimit]
	}

	sessionID := uuid.New()
	playerID := uuid.New()
	now := s.clock.Now().UTC()

	snapshots := make([]SessionQuestionSnapshot, 0, len(candidates))
	for idx, q := range candidates {
		pubContent, err := s.engine.BuildPublicPayload(q.Type, q.Content, seed+int64(idx+1), rules.ShuffleOptions)
		if err != nil {
			return CreateSessionResponse{}, err
		}
		snapshots = append(snapshots, SessionQuestionSnapshot{
			ID:               uuid.New(),
			SessionID:        sessionID,
			SourceQuestionID: &candidates[idx].ID,
			TopicID:          q.TopicID,
			TopicTitle:       q.TopicTitle,
			OrderIndex:       idx,
			Type:             q.Type,
			PublicContent:    pubContent,
			AnswerSchema:     q.AnswerSchema,
			Settings:         q.Settings,
			Explanation:      q.Explanation,
		})
	}

	displayName := resolveDisplayName(caller, input.DisplayName)
	qStart := now
	var qDead *time.Time
	if qDur := handler.QuestionDuration(rules, snapshots[0].Settings); qDur > 0 {
		d := now.Add(qDur)
		qDead = &d
	}
	var sDead *time.Time
	if sDur := handler.SessionDuration(rules); sDur > 0 {
		d := now.Add(sDur)
		sDead = &d
	}

	state := HotSessionState{
		ID:                   sessionID,
		QuizID:               &src.ID,
		QuizTitle:            src.Title,
		HostUserID:           regUserID,
		Mode:                 modeID,
		Rules:                rules,
		Status:               SessionStatusInProgress,
		Version:              1,
		CurrentQuestionIndex: 0,
		TotalQuestions:       len(snapshots),
		ShuffleSeed:          seed,
		StartedAt:            &now,
		QuestionStartedAt:    &qStart,
		QuestionDeadlineAt:   qDead,
		SessionDeadlineAt:    sDead,
		PausedRemainingMs:    0,
		CreatedAt:            now,
		Player: SessionPlayerRecord{
			ID:              playerID,
			SessionID:       sessionID,
			UserID:          regUserID,
			GuestID:         guestID,
			DisplayName:     displayName,
			PlayerTokenHash: playerTokenHash,
			Status:          "active",
			JoinedAt:        now,
		},
		Questions: snapshots,
		Answers:   []PlayerAnswerRecord{},
	}

	if err := s.repo.CreateSession(ctx, state); err != nil {
		return CreateSessionResponse{}, err
	}
	_ = s.cache.Set(ctx, state)

	userFlags := s.ensureUserFlagsLoaded(ctx, regUserID)

	return CreateSessionResponse{
		Session:     s.toPublicSnapshot(state, handler, now, userFlags),
		PlayerToken: playerToken,
	}, nil
}

// GetSession retrieves active session progress from Redis hot cache (0 DB reads on warm non-expired hit), falling back to PostgreSQL.
func (s *Service) GetSession(ctx context.Context, caller *contracts.Principal, sessionID uuid.UUID, playerToken string) (PublicSessionSnapshot, error) {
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
		_ = s.cache.Set(ctx, state)
	}

	if hasExpiredActiveDeadline(state, now) {
		updated, mutErr := s.reconcileExpiredDeadline(ctx, caller, sessionID, playerToken)
		if mutErr != nil {
			return PublicSessionSnapshot{}, mutErr
		}
		state = updated
		_ = s.cache.Set(ctx, state)
	}

	userFlags := s.ensureUserFlagsLoaded(ctx, state.Player.UserID)
	return s.toPublicSnapshot(state, handler, now, userFlags), nil
}

// SubmitAnswer grades the current question idempotently, computes scoring deltas, updates progress, and advances state.
func (s *Service) SubmitAnswer(
	ctx context.Context,
	caller *contracts.Principal,
	sessionID uuid.UUID,
	playerToken string,
	input SubmitAnswerInput,
) (SubmitAnswerOutcome, error) {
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

		// Idempotent replay check before status checks so late retries on final question return stored result cleanly.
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

		if state.Status == SessionStatusCompleted || state.Status == SessionStatusCancelled {
			return MutationChanges{}, apperr.Conflict(apperr.ErrSessionCompleted, nil)
		}
		if state.Status == SessionStatusPaused {
			return MutationChanges{}, apperr.Conflict(apperr.ErrSessionPaused, nil)
		}

		now := s.clock.Now().UTC()

		// Global timer expiration Check (e.g. time_attack)
		if state.SessionDeadlineAt != nil && now.After(state.SessionDeadlineAt.Add(submissionGrace)) {
			sum, topics := completeSessionInPlace(state, handler, *state.SessionDeadlineAt)
			shouldCache = true
			postCommitErr = apperr.Conflict(apperr.ErrSessionCompleted, map[string]any{"sessionId": state.ID.String()})
			return MutationChanges{
				StateChanged:   true,
				ResultSummary:  &sum,
				TopicBreakdown: topics,
				EndedAt:        state.EndedAt,
			}, nil
		}

		if state.CurrentQuestionIndex < 0 || state.CurrentQuestionIndex >= len(state.Questions) {
			return MutationChanges{}, apperr.Conflict(apperr.ErrSessionCompleted, nil)
		}
		currQ := state.Questions[state.CurrentQuestionIndex]
		if input.SessionQuestionID != currQ.ID {
			return MutationChanges{}, apperr.Conflict(apperr.ErrQuestionExpired, map[string]any{
				"sessionQuestionId": input.SessionQuestionID.String(),
			})
		}

		if _, alreadyAnswered := findAnswerForQuestion(state.Answers, currQ.ID); alreadyAnswered {
			return MutationChanges{}, apperr.Conflict(apperr.ErrQuestionExpired, map[string]any{
				"sessionQuestionId": currQ.ID.String(),
				"reason":            "already_answered",
			})
		}

		// Per-question timer expiration check (classic) -> persist timeout settle & return 409 ERR_QUESTION_EXPIRED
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

		// Deterministic answer evaluation through QuestionEngine
		eval, err := s.engine.Evaluate(currQ.Type, currQ.AnswerSchema, currQ.Settings, trimmedSub)
		if err != nil {
			return MutationChanges{}, err
		}

		speedWindowMs := handler.SpeedWindow(state.Rules, currQ.Settings).Milliseconds()
		latencyMs := computeClampedLatencyMs(state.QuestionStartedAt, now, speedWindowMs)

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

		if state.Rules.ImmediateFeedback {
			// Freeze per-question deadline while learner reviews explanation & clicks Next/Finish.
			state.QuestionDeadlineAt = nil
		} else {
			sum, topics := advanceOrCompleteInPlace(state, handler, now)
			if sum != nil {
				changes.ResultSummary = sum
				changes.TopicBreakdown = topics
				changes.EndedAt = state.EndedAt
			}
		}

		shouldCache = true
		snap := s.toPublicSnapshot(*state, handler, now, nil)
		outcome = SubmitAnswerOutcome{
			IdempotentReplay:  false,
			SessionQuestionID: currQ.ID,
			PointsAwarded:     newAns.PointsAwarded,
			ScoreBreakdown:    newAns.ScoreBreakdown,
			Session:           snap,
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
		_ = s.cache.Set(ctx, updatedState)
	}
	if postCommitErr != nil {
		return SubmitAnswerOutcome{}, postCommitErr
	}

	handler, _ := s.modes.Get(updatedState.Mode)
	userFlags := s.ensureUserFlagsLoaded(ctx, updatedState.Player.UserID)
	outcome.Session = s.toPublicSnapshot(updatedState, handler, s.clock.Now().UTC(), userFlags)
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
	var postCommitErr error

	updatedState, err := s.repo.MutateSession(ctx, sessionID, func(_ context.Context, state *HotSessionState) (MutationChanges, error) {
		if err := authorizeSessionAccess(*state, caller, playerToken); err != nil {
			return MutationChanges{}, err
		}
		handler, ok := s.modes.Get(state.Mode)
		if !ok {
			return MutationChanges{}, apperr.Internal(apperr.New(apperr.ErrGameModeNotFound, http.StatusInternalServerError, nil))
		}
		if state.Status == SessionStatusCompleted || state.Status == SessionStatusCancelled {
			return MutationChanges{}, apperr.Conflict(apperr.ErrSessionCompleted, nil)
		}
		if state.Status == SessionStatusPaused {
			return MutationChanges{}, apperr.Conflict(apperr.ErrSessionPaused, nil)
		}

		now := s.clock.Now().UTC()
		if state.SessionDeadlineAt != nil && now.After(state.SessionDeadlineAt.Add(submissionGrace)) {
			sum, topics := completeSessionInPlace(state, handler, *state.SessionDeadlineAt)
			postCommitErr = apperr.Conflict(apperr.ErrSessionCompleted, map[string]any{"sessionId": state.ID.String()})
			return MutationChanges{
				StateChanged:   true,
				ResultSummary:  &sum,
				TopicBreakdown: topics,
				EndedAt:        state.EndedAt,
			}, nil
		}

		if state.CurrentQuestionIndex < 0 || state.CurrentQuestionIndex >= len(state.Questions) {
			sum, topics := completeSessionInPlace(state, handler, now)
			return MutationChanges{
				StateChanged:   true,
				ResultSummary:  &sum,
				TopicBreakdown: topics,
				EndedAt:        state.EndedAt,
			}, nil
		}

		currQ := state.Questions[state.CurrentQuestionIndex]
		_, alreadySettled := findAnswerForQuestion(state.Answers, currQ.ID)
		if alreadySettled {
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

		// Permanent skip resets streak, adds zero score/penalty, leaves user_question_progress untouched.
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

		sum, topics := advanceOrCompleteInPlace(state, handler, now)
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

	_ = s.cache.Set(ctx, updatedState)
	if postCommitErr != nil {
		return PublicSessionSnapshot{}, postCommitErr
	}

	handler, _ := s.modes.Get(updatedState.Mode)
	return s.toPublicSnapshot(updatedState, handler, s.clock.Now().UTC(), s.ensureUserFlagsLoaded(ctx, updatedState.Player.UserID)), nil
}

// PauseSession suspends an active session that allows pausing, preserving remaining timer milliseconds.
func (s *Service) PauseSession(ctx context.Context, caller *contracts.Principal, sessionID uuid.UUID, playerToken string) (PublicSessionSnapshot, error) {
	updatedState, err := s.repo.MutateSession(ctx, sessionID, func(_ context.Context, state *HotSessionState) (MutationChanges, error) {
		if err := authorizeSessionAccess(*state, caller, playerToken); err != nil {
			return MutationChanges{}, err
		}
		if !state.Rules.AllowPause {
			return MutationChanges{}, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"feature": "pause"})
		}
		if state.Status == SessionStatusCompleted || state.Status == SessionStatusCancelled {
			return MutationChanges{}, apperr.Conflict(apperr.ErrSessionCompleted, nil)
		}
		if state.Status == SessionStatusPaused {
			return MutationChanges{}, apperr.Conflict(apperr.ErrSessionPaused, nil)
		}

		now := s.clock.Now().UTC()
		remMs := 0
		if state.QuestionDeadlineAt != nil {
			rem := state.QuestionDeadlineAt.Sub(now)
			if rem > 0 {
				remMs = int(rem.Milliseconds())
			}
		} else if state.SessionDeadlineAt != nil {
			rem := state.SessionDeadlineAt.Sub(now)
			if rem > 0 {
				remMs = int(rem.Milliseconds())
			}
		}

		state.PausedRemainingMs = remMs
		state.QuestionDeadlineAt = nil
		state.SessionDeadlineAt = nil
		state.Status = SessionStatusPaused

		return MutationChanges{StateChanged: true}, nil
	})
	if err != nil {
		return PublicSessionSnapshot{}, err
	}

	_ = s.cache.Set(ctx, updatedState)
	handler, _ := s.modes.Get(updatedState.Mode)
	return s.toPublicSnapshot(updatedState, handler, s.clock.Now().UTC(), s.ensureUserFlagsLoaded(ctx, updatedState.Player.UserID)), nil
}

// ResumeSession resumes a paused session and restores server-authoritative deadlines without penalizing pause time.
func (s *Service) ResumeSession(ctx context.Context, caller *contracts.Principal, sessionID uuid.UUID, playerToken string) (PublicSessionSnapshot, error) {
	updatedState, err := s.repo.MutateSession(ctx, sessionID, func(_ context.Context, state *HotSessionState) (MutationChanges, error) {
		if err := authorizeSessionAccess(*state, caller, playerToken); err != nil {
			return MutationChanges{}, err
		}
		handler, ok := s.modes.Get(state.Mode)
		if !ok {
			return MutationChanges{}, apperr.Internal(apperr.New(apperr.ErrGameModeNotFound, http.StatusInternalServerError, nil))
		}
		if state.Status == SessionStatusCompleted || state.Status == SessionStatusCancelled {
			return MutationChanges{}, apperr.Conflict(apperr.ErrSessionCompleted, nil)
		}
		if state.Status != SessionStatusPaused {
			return MutationChanges{}, apperr.Conflict(apperr.ErrSessionNotPaused, nil)
		}

		now := s.clock.Now().UTC()
		remDur := time.Duration(state.PausedRemainingMs) * time.Millisecond

		if state.CurrentQuestionIndex >= 0 && state.CurrentQuestionIndex < len(state.Questions) {
			currQ := state.Questions[state.CurrentQuestionIndex]
			if _, settled := findAnswerForQuestion(state.Answers, currQ.ID); !settled {
				if qDur := handler.QuestionDuration(state.Rules, currQ.Settings); qDur > 0 {
					dead := now.Add(remDur)
					started := now.Add(-(qDur - remDur))
					state.QuestionDeadlineAt = &dead
					state.QuestionStartedAt = &started
				} else if state.QuestionStartedAt == nil {
					state.QuestionStartedAt = &now
				}
			}
		}
		if handler.SessionDuration(state.Rules) > 0 && remDur > 0 {
			sDead := now.Add(remDur)
			state.SessionDeadlineAt = &sDead
		}

		state.PausedRemainingMs = 0
		state.Status = SessionStatusInProgress

		return MutationChanges{StateChanged: true}, nil
	})
	if err != nil {
		return PublicSessionSnapshot{}, err
	}

	_ = s.cache.Set(ctx, updatedState)
	handler, _ := s.modes.Get(updatedState.Mode)
	return s.toPublicSnapshot(updatedState, handler, s.clock.Now().UTC(), s.ensureUserFlagsLoaded(ctx, updatedState.Player.UserID)), nil
}

// FinishSession explicitly completes an active or paused session early and persists game_results.
func (s *Service) FinishSession(ctx context.Context, caller *contracts.Principal, sessionID uuid.UUID, playerToken string) (PublicSessionSnapshot, error) {
	updatedState, err := s.repo.MutateSession(ctx, sessionID, func(_ context.Context, state *HotSessionState) (MutationChanges, error) {
		if err := authorizeSessionAccess(*state, caller, playerToken); err != nil {
			return MutationChanges{}, err
		}
		handler, ok := s.modes.Get(state.Mode)
		if !ok {
			return MutationChanges{}, apperr.Internal(apperr.New(apperr.ErrGameModeNotFound, http.StatusInternalServerError, nil))
		}
		if state.Status == SessionStatusCompleted {
			return MutationChanges{}, nil
		}

		now := s.clock.Now().UTC()
		sum, topics := completeSessionInPlace(state, handler, now)
		return MutationChanges{
			StateChanged:   true,
			ResultSummary:  &sum,
			TopicBreakdown: topics,
			EndedAt:        state.EndedAt,
		}, nil
	})
	if err != nil {
		return PublicSessionSnapshot{}, err
	}

	_ = s.cache.Set(ctx, updatedState)
	handler, _ := s.modes.Get(updatedState.Mode)
	return s.toPublicSnapshot(updatedState, handler, s.clock.Now().UTC(), s.ensureUserFlagsLoaded(ctx, updatedState.Player.UserID)), nil
}

// GetResult returns complete summary, topic analytics, and ordered question reviews once the session is completed.
func (s *Service) GetResult(ctx context.Context, caller *contracts.Principal, sessionID uuid.UUID, playerToken string) (GameResultDetail, error) {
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
		_ = s.cache.Set(ctx, state)
	} else if !fromCache {
		_ = s.cache.Set(ctx, state)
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

	answerByQ := make(map[uuid.UUID]PlayerAnswerRecord, len(state.Answers))
	for _, ans := range state.Answers {
		answerByQ[ans.SessionQuestionID] = ans
	}

	reviews := make([]QuestionReviewItem, 0, len(state.Questions))
	for _, q := range state.Questions {
		isFlagged := false
		if q.SourceQuestionID != nil && userFlags != nil {
			isFlagged = userFlags[*q.SourceQuestionID]
		}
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
		QuestionReviews: reviews,
	}, nil
}

// ListHistory retrieves paginated solo session history for registered accounts, rejecting Guest JWT callers.
func (s *Service) ListHistory(ctx context.Context, caller contracts.Principal, filter GameHistoryFilter) (GameHistoryResult, error) {
	if caller.IsGuest || caller.Role == contracts.RoleGuest {
		return GameHistoryResult{}, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"feature": "game_history"})
	}
	return s.repo.ListHistory(ctx, caller.UserID, filter)
}

// SetQuestionFlag toggles persistent bookmark flag for registered accounts on an accessible question in user_question_progress.
func (s *Service) SetQuestionFlag(ctx context.Context, caller *contracts.Principal, questionID uuid.UUID, flagged bool) (bool, error) {
	if caller == nil {
		return false, apperr.Unauthorized(apperr.ErrUnauthorized)
	}
	if caller.IsGuest || caller.Role == contracts.RoleGuest {
		return false, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"feature": "question_flag"})
	}
	if questionID == uuid.Nil {
		return false, apperr.Validation(map[string]any{"field": "questionId", "reason": "required"})
	}
	qMeta, err := s.repo.LoadQuestionPlayableInfo(ctx, questionID)
	if err != nil {
		return false, err
	}
	if err := ensureQuizPlayable(qMeta, caller, &caller.UserID); err != nil {
		return false, err
	}
	res, err := s.repo.SetQuestionFlag(ctx, caller.UserID, questionID, flagged, s.clock.Now().UTC())
	if err != nil {
		return false, err
	}
	_ = s.cache.SetUserFlag(ctx, caller.UserID, questionID, res)
	return res, nil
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
	_ = s.cache.SetUserFlags(ctx, *userID, flags)
	return flags
}

// GetQuizProgressSummary returns wrong/flagged/mastered counts on quizID for registered accounts.
func (s *Service) GetQuizProgressSummary(ctx context.Context, caller *contracts.Principal, quizID uuid.UUID) (QuizProgressSummary, error) {
	if caller == nil {
		return QuizProgressSummary{}, apperr.Unauthorized(apperr.ErrUnauthorized)
	}
	if caller.IsGuest || caller.Role == contracts.RoleGuest {
		return QuizProgressSummary{}, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"feature": "quiz_progress"})
	}
	if quizID == uuid.Nil {
		return QuizProgressSummary{}, apperr.Validation(map[string]any{"field": "quizId", "reason": "required"})
	}
	return s.repo.GetQuizProgressSummary(ctx, caller.UserID, quizID)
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
			sum, topics := completeSessionInPlace(state, handler, *state.SessionDeadlineAt)
			return MutationChanges{
				StateChanged:   true,
				ResultSummary:  &sum,
				TopicBreakdown: topics,
				EndedAt:        state.EndedAt,
			}, nil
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

func (s *Service) toPublicSnapshot(state HotSessionState, handler ModeHandler, now time.Time, userFlags map[uuid.UUID]bool) PublicSessionSnapshot {
	var caps ModeCapabilities
	if handler != nil {
		caps = handler.Descriptor().Capabilities
	}

	history := make([]AnsweredSummaryItem, 0, len(state.Answers))
	orderByQID := make(map[uuid.UUID]int, len(state.Questions))
	for _, q := range state.Questions {
		orderByQID[q.ID] = q.OrderIndex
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
		currPublic   *PublicQuestionDTO
		currFeedback *CurrentQuestionFeedback
		awaitingNext bool
	)

	hasMore := state.CurrentQuestionIndex+1 < len(state.Questions)
	if state.Status != SessionStatusCompleted && state.Status != SessionStatusCancelled &&
		state.CurrentQuestionIndex >= 0 && state.CurrentQuestionIndex < len(state.Questions) {
		currQ := state.Questions[state.CurrentQuestionIndex]
		isFlagged := false
		if currQ.SourceQuestionID != nil && userFlags != nil {
			isFlagged = userFlags[*currQ.SourceQuestionID]
		}
		currPublic = &PublicQuestionDTO{
			ID:               currQ.ID,
			SourceQuestionID: currQ.SourceQuestionID,
			TopicID:          currQ.TopicID,
			TopicTitle:       currQ.TopicTitle,
			OrderIndex:       currQ.OrderIndex,
			Type:             currQ.Type,
			Content:          currQ.PublicContent,
			Settings:         currQ.Settings,
			IsFlagged:        isFlagged,
		}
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
		ID:                      state.ID,
		QuizID:                  state.QuizID,
		QuizTitle:               state.QuizTitle,
		Mode:                    state.Mode,
		Rules:                   state.Rules,
		Capabilities:            caps,
		Status:                  state.Status,
		Version:                 state.Version,
		CurrentQuestionIndex:    state.CurrentQuestionIndex,
		TotalQuestions:          state.TotalQuestions,
		AwaitingNext:            awaitingNext,
		HasMoreQuestions:        hasMore,
		ServerNow:               now,
		StartedAt:               state.StartedAt,
		EndedAt:                 state.EndedAt,
		QuestionStartedAt:       state.QuestionStartedAt,
		QuestionDeadlineAt:      state.QuestionDeadlineAt,
		SessionDeadlineAt:       state.SessionDeadlineAt,
		PausedRemainingMs:       state.PausedRemainingMs,
		Player:                  PublicPlayerState{
			ID:             state.Player.ID,
			DisplayName:    state.Player.DisplayName,
			Score:          state.Player.Score,
			Streak:         state.Player.Streak,
			BestStreak:     state.Player.BestStreak,
			CorrectCount:   state.Player.CorrectCount,
			AnsweredCount:  state.Player.AnsweredCount,
			TotalLatencyMs: state.Player.TotalLatencyMs,
		},
		CurrentQuestion:         currPublic,
		CurrentQuestionFeedback: currFeedback,
		AnsweredHistory:         history,
	}
}

func registeredUserID(caller *contracts.Principal) *uuid.UUID {
	if caller == nil || caller.IsGuest || caller.Role == contracts.RoleGuest || caller.UserID == uuid.Nil {
		return nil
	}
	id := caller.UserID
	return &id
}

func ensureQuizPlayable(src QuizSource, caller *contracts.Principal, regUserID *uuid.UUID) error {
	if src.Status == "archived" {
		return apperr.Forbidden(apperr.ErrForbidden, map[string]any{"reason": "quiz_archived"})
	}
	isOwnerOrAdmin := false
	if caller != nil && caller.Role == contracts.RoleAdmin {
		isOwnerOrAdmin = true
	} else if regUserID != nil && src.OwnerID != nil && *src.OwnerID == *regUserID {
		isOwnerOrAdmin = true
	}
	if isOwnerOrAdmin {
		return nil
	}
	if src.Status != "published" || (src.Visibility != "public" && src.Visibility != "unlisted") {
		return apperr.Forbidden(apperr.ErrForbidden, map[string]any{"reason": "quiz_not_playable"})
	}
	return nil
}

func authorizeSessionAccess(state HotSessionState, caller *contracts.Principal, playerToken string) error {
	if state.Player.UserID != nil {
		if caller == nil || caller.IsGuest || caller.Role == contracts.RoleGuest || caller.UserID != *state.Player.UserID {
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
	gotHash := hashPlayerToken(trimmed)
	if subtle.ConstantTimeCompare([]byte(gotHash), []byte(state.Player.PlayerTokenHash)) != 1 {
		return apperr.Forbidden(apperr.ErrForbidden, map[string]any{"resource": "session"})
	}
	return nil
}

func filterQuizQuestions(questions []QuizQuestionSource, progress map[uuid.UUID]QuestionProgressEntry, rules SessionRules) []QuizQuestionSource {
	topicSet := make(map[string]struct{}, len(rules.TopicIDs))
	for _, tid := range rules.TopicIDs {
		topicSet[tid] = struct{}{}
	}
	out := make([]QuizQuestionSource, 0, len(questions))
	for _, q := range questions {
		if len(topicSet) > 0 {
			if q.TopicID == nil {
				continue
			}
			if _, ok := topicSet[q.TopicID.String()]; !ok {
				continue
			}
		}
		if rules.ReviewFilter != ReviewAll {
			entry, has := progress[q.ID]
			switch rules.ReviewFilter {
			case ReviewWrong:
				if !has || entry.Status != ProgressStatusWrong {
					continue
				}
			case ReviewFlagged:
				if !has || !entry.IsFlagged {
					continue
				}
			case ReviewWrongOrFlagged:
				if !has || (entry.Status != ProgressStatusWrong && !entry.IsFlagged) {
					continue
				}
			}
		}
		out = append(out, q)
	}
	return out
}

func shuffleQuestions(items []QuizQuestionSource, seed int64) {
	rng := mrand.New(mrand.NewPCG(uint64(seed), uint64(seed)^0x9e3779b97f4a7c15))
	rng.Shuffle(len(items), func(i, j int) {
		items[i], items[j] = items[j], items[i]
	})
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
	sum, topics := advanceOrCompleteInPlace(state, handler, now)
	return MutationChanges{
		StateChanged:   true,
		NewAnswer:      &timeoutAns,
		ResultSummary:  sum,
		TopicBreakdown: topics,
		EndedAt:        state.EndedAt,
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

func computeClampedLatencyMs(startedAt *time.Time, now time.Time, maxWindowMs int64) int64 {
	if startedAt == nil {
		return 0
	}
	elapsed := now.Sub(*startedAt).Milliseconds()
	if elapsed < 0 {
		return 0
	}
	if maxWindowMs > 0 && elapsed > maxWindowMs {
		return maxWindowMs
	}
	return elapsed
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

func generatePlayerSecret() (string, string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	return token, hashPlayerToken(token), nil
}

func hashPlayerToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func cryptoSeed() int64 {
	n, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		return time.Now().UnixNano()
	}
	return n.Int64()
}

func derefTime(ptr *time.Time, fallback time.Time) time.Time {
	if ptr != nil {
		return *ptr
	}
	return fallback
}
