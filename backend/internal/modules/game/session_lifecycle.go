package game

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/quizplay"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/security"
)

const submissionGrace = 1000 * time.Millisecond

// Service orchestrates server-authoritative game sessions, mode/scoring execution, hot caching, and analytics.
type Service struct {
	repo       Repository
	quizReader contracts.QuizSourceReader
	cache      HotStateStore
	modes      *ModeRegistry
	scoring    *ScoringPipeline
	engine     contracts.QuestionEngine
	policy     contracts.PolicyProvider
	clock      clock.Clock
	log        *slog.Logger
}

// NewService constructs a game Service resolving contracts.QuizSourceReader from repo if implemented.
func NewService(
	repo Repository,
	cache HotStateStore,
	modes *ModeRegistry,
	scoring *ScoringPipeline,
	engine contracts.QuestionEngine,
	policy contracts.PolicyProvider,
	clk clock.Clock,
) *Service {
	var qr contracts.QuizSourceReader
	if candidate, ok := repo.(contracts.QuizSourceReader); ok {
		qr = candidate
	}
	return NewServiceWithQuizReader(repo, qr, cache, modes, scoring, engine, policy, clk, nil)
}

// NewServiceWithQuizReader constructs a game Service with an explicit decoupled contracts.QuizSourceReader and logger.
func NewServiceWithQuizReader(
	repo Repository,
	quizReader contracts.QuizSourceReader,
	cache HotStateStore,
	modes *ModeRegistry,
	scoring *ScoringPipeline,
	engine contracts.QuestionEngine,
	policy contracts.PolicyProvider,
	clk clock.Clock,
	log *slog.Logger,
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
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		repo:       repo,
		quizReader: quizReader,
		cache:      cache,
		modes:      modes,
		scoring:    scoring,
		engine:     engine,
		policy:     policy,
		clock:      clk,
		log:        log,
	}
}

// ListModes returns all registered game mode descriptors and normalized defaults.
func (s *Service) ListModes() []ModeDescriptor {
	return s.modes.List()
}

// CreateSession initializes an immutable session snapshot in PostgreSQL and caches hot state in Redis.
func (s *Service) CreateSession(ctx context.Context, caller *contracts.Principal, input CreateSessionInput) (CreateSessionResponse, error) {
	if err := rejectRoomScopedGuest(caller); err != nil {
		return CreateSessionResponse{}, err
	}
	if input.QuizID == uuid.Nil {
		return CreateSessionResponse{}, apperr.Validation(map[string]any{"field": "quizId", "reason": "required"})
	}
	modeID := strings.TrimSpace(input.Mode)
	handler, ok := s.modes.Get(modeID)
	if !ok {
		return CreateSessionResponse{}, apperr.New(apperr.ErrGameModeNotFound, http.StatusBadRequest, map[string]any{"mode": modeID})
	}

	regUserID, playerToken, playerTokenHash, guestID, err := s.authorizeCreateCaller(ctx, caller)
	if err != nil {
		return CreateSessionResponse{}, err
	}

	rules, err := handler.NormalizeRules(input.Rules, caller)
	if err != nil {
		return CreateSessionResponse{}, err
	}
	if s.quizReader == nil {
		return CreateSessionResponse{}, apperr.Internal(errors.New("quiz source reader not initialized"))
	}
	src, err := s.quizReader.LoadQuizSource(ctx, input.QuizID, regUserID)
	if err != nil {
		return CreateSessionResponse{}, err
	}
	if err := quizplay.EnsureQuizPlayable(src, caller, regUserID); err != nil {
		return CreateSessionResponse{}, err
	}

	candidates := quizplay.FilterQuestions(src.Questions, src.Progress, rules)
	if len(candidates) == 0 {
		return CreateSessionResponse{}, apperr.New(apperr.ErrNoMatchingQuestions, http.StatusBadRequest, nil)
	}

	seed := quizplay.CryptoSeed()
	if rules.ShuffleQuestions && len(candidates) > 1 {
		quizplay.ShuffleQuestions(candidates, seed)
	}
	if rules.QuestionLimit > 0 && rules.QuestionLimit < len(candidates) {
		candidates = candidates[:rules.QuestionLimit]
	}

	sessionID := uuid.New()
	now := s.clock.Now().UTC()
	snapshots, err := quizplay.BuildQuestionSnapshots(s.engine, sessionID, candidates, seed, rules.ShuffleOptions)
	if err != nil {
		return CreateSessionResponse{}, err
	}

	state := buildInitialSessionState(sessionID, src, regUserID, guestID, modeID, rules, seed, resolveDisplayName(caller, input.DisplayName), playerTokenHash, snapshots, handler, now)
	if err := s.repo.CreateSession(ctx, state); err != nil {
		return CreateSessionResponse{}, err
	}
	s.cacheStateBestEffort(ctx, state)

	userFlags := s.ensureUserFlagsLoaded(ctx, regUserID)
	return CreateSessionResponse{
		Session:     s.toPublicSnapshot(state, handler, now, userFlags),
		PlayerToken: playerToken,
	}, nil
}

func (s *Service) authorizeCreateCaller(ctx context.Context, caller *contracts.Principal) (*uuid.UUID, string, string, *uuid.UUID, error) {
	regUserID := caller.RegisteredUUID()
	if regUserID != nil {
		if caller.Role != contracts.RoleAdmin && !caller.Capabilities[contracts.CapPlayPublicSolo] {
			return nil, "", "", nil, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"requiredCapability": contracts.CapPlayPublicSolo})
		}
		return regUserID, "", "", nil, nil
	}
	policy, err := s.policy.Capabilities(ctx)
	if err != nil {
		return nil, "", "", nil, err
	}
	if !policy.AllowAnonymousSolo {
		return nil, "", "", nil, apperr.Forbidden(apperr.ErrAnonymousSoloDisabled, nil)
	}
	var guestID *uuid.UUID
	if caller != nil && caller.IsGuestPrincipal() && caller.UserID != uuid.Nil {
		gid := caller.UserID
		guestID = &gid
	}
	tok, hash, err := security.GenerateSecretToken()
	if err != nil {
		return nil, "", "", nil, apperr.Internal(err)
	}
	return nil, tok, hash, guestID, nil
}

func buildInitialSessionState(
	sessionID uuid.UUID,
	src QuizSource,
	regUserID, guestID *uuid.UUID,
	modeID string,
	rules SessionRules,
	seed int64,
	displayName, playerTokenHash string,
	snapshots []SessionQuestionSnapshot,
	handler ModeHandler,
	now time.Time,
) HotSessionState {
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
	return HotSessionState{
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
		QuestionStartedAt:    &now,
		QuestionDeadlineAt:   qDead,
		SessionDeadlineAt:    sDead,
		PausedRemainingMs:    0,
		CreatedAt:            now,
		Player: SessionPlayerRecord{
			ID:              uuid.New(),
			SessionID:       sessionID,
			UserID:          regUserID,
			GuestID:         guestID,
			DisplayName:     displayName,
			PlayerTokenHash: playerTokenHash,
			RemainingLives:  rules.MaxLives,
			Status:          "active",
			JoinedAt:        now,
		},
		Questions:       snapshots,
		Answers:         []PlayerAnswerRecord{},
		FreeSheetDrafts: map[string]json.RawMessage{},
	}
}

// PauseSession suspends an active session that allows pausing, preserving remaining timer milliseconds.
func (s *Service) PauseSession(ctx context.Context, caller *contracts.Principal, sessionID uuid.UUID, playerToken string) (PublicSessionSnapshot, error) {
	if err := rejectRoomScopedGuest(caller); err != nil {
		return PublicSessionSnapshot{}, err
	}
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
			if rem := state.QuestionDeadlineAt.Sub(now); rem > 0 {
				remMs = int(rem.Milliseconds())
			}
		} else if state.SessionDeadlineAt != nil {
			if rem := state.SessionDeadlineAt.Sub(now); rem > 0 {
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

	s.cacheStateBestEffort(ctx, updatedState)
	handler, _ := s.modes.Get(updatedState.Mode)
	return s.toPublicSnapshot(updatedState, handler, s.clock.Now().UTC(), s.ensureUserFlagsLoaded(ctx, updatedState.Player.UserID)), nil
}

// ResumeSession resumes a paused session and restores server-authoritative deadlines without penalizing pause time.
func (s *Service) ResumeSession(ctx context.Context, caller *contracts.Principal, sessionID uuid.UUID, playerToken string) (PublicSessionSnapshot, error) {
	if err := rejectRoomScopedGuest(caller); err != nil {
		return PublicSessionSnapshot{}, err
	}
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
		if handler.SessionDuration(state.Rules) > 0 {
			if remDur <= 0 {
				return finalizeSessionChangesInPlace(state, handler, s.engine, s.scoring, now), nil
			}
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

	s.cacheStateBestEffort(ctx, updatedState)
	handler, _ := s.modes.Get(updatedState.Mode)
	return s.toPublicSnapshot(updatedState, handler, s.clock.Now().UTC(), s.ensureUserFlagsLoaded(ctx, updatedState.Player.UserID)), nil
}

// FinishSession explicitly completes an active or paused session early and persists game_results.
func (s *Service) FinishSession(ctx context.Context, caller *contracts.Principal, sessionID uuid.UUID, playerToken string) (PublicSessionSnapshot, error) {
	if err := rejectRoomScopedGuest(caller); err != nil {
		return PublicSessionSnapshot{}, err
	}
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
		return finalizeSessionChangesInPlace(state, handler, s.engine, s.scoring, s.clock.Now().UTC()), nil
	})
	if err != nil {
		return PublicSessionSnapshot{}, err
	}

	s.cacheStateBestEffort(ctx, updatedState)
	handler, _ := s.modes.Get(updatedState.Mode)
	return s.toPublicSnapshot(updatedState, handler, s.clock.Now().UTC(), s.ensureUserFlagsLoaded(ctx, updatedState.Player.UserID)), nil
}

// ListHistory retrieves paginated solo session history for registered accounts, rejecting Guest JWT callers.
func (s *Service) ListHistory(ctx context.Context, caller contracts.Principal, filter GameHistoryFilter) (GameHistoryResult, error) {
	if caller.IsGuestPrincipal() {
		return GameHistoryResult{}, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"feature": "game_history"})
	}
	return s.repo.ListHistory(ctx, caller.UserID, filter)
}

// SetQuestionFlag toggles persistent bookmark flag for registered accounts on an accessible question in user_question_progress.
func (s *Service) SetQuestionFlag(ctx context.Context, caller *contracts.Principal, questionID uuid.UUID, flagged bool) (bool, error) {
	if caller == nil {
		return false, apperr.Unauthorized(apperr.ErrUnauthorized)
	}
	if caller.IsGuestPrincipal() {
		return false, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"feature": "question_flag"})
	}
	if questionID == uuid.Nil {
		return false, apperr.Validation(map[string]any{"field": "questionId", "reason": "required"})
	}
	qMeta, err := s.repo.LoadQuestionPlayableInfo(ctx, questionID)
	if err != nil {
		return false, err
	}
	if err := quizplay.EnsureQuizPlayable(qMeta, caller, &caller.UserID); err != nil {
		return false, err
	}
	res, err := s.repo.SetQuestionFlag(ctx, caller.UserID, questionID, flagged, s.clock.Now().UTC())
	if err != nil {
		return false, err
	}
	if err := s.cache.SetUserFlag(ctx, caller.UserID, questionID, res); err != nil {
		s.log.Warn("game set user flag cache failed", "user_id", caller.UserID.String(), "error", err)
	}
	return res, nil
}

// GetQuizProgressSummary returns wrong/flagged/mastered counts on quizID for registered accounts.
func (s *Service) GetQuizProgressSummary(ctx context.Context, caller *contracts.Principal, quizID uuid.UUID) (QuizProgressSummary, error) {
	if caller == nil {
		return QuizProgressSummary{}, apperr.Unauthorized(apperr.ErrUnauthorized)
	}
	if caller.IsGuestPrincipal() {
		return QuizProgressSummary{}, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"feature": "quiz_progress"})
	}
	if quizID == uuid.Nil {
		return QuizProgressSummary{}, apperr.Validation(map[string]any{"field": "quizId", "reason": "required"})
	}
	return s.repo.GetQuizProgressSummary(ctx, caller.UserID, quizID)
}

func rejectRoomScopedGuest(caller *contracts.Principal) error {
	if caller != nil && caller.IsGuestPrincipal() && strings.TrimSpace(caller.RoomCode) != "" {
		return apperr.Forbidden(apperr.ErrForbidden, map[string]any{"resource": "solo_game"})
	}
	return nil
}

func (s *Service) cacheStateBestEffort(ctx context.Context, state HotSessionState) {
	if err := s.cache.Set(ctx, state); err != nil {
		s.log.Warn("game redis cache set failed", "session_id", state.ID.String(), "error", err)
	}
}
