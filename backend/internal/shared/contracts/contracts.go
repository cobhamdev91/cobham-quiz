// Package contracts defines Single-Source-of-Truth shared domain contracts, roles, capabilities, and cross-module interfaces.
package contracts

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// System settings keys stored in system_settings.
const (
	// SystemSettingAccessPolicyKey is the JSONB key storing the live AccessPolicy configuration.
	SystemSettingAccessPolicyKey = "access_policy"
)

// User and session roles.
const (
	// RoleGuest identifies an ephemeral room-scoped or solo guest identity.
	RoleGuest = "guest"
	// RolePlayer identifies a standard registered learner account.
	RolePlayer = "player"
	// RoleCreator identifies a registered instructor/author account allowed to build quizzes.
	RoleCreator = "creator"
	// RoleAdmin identifies a platform administrator with full system governance permissions.
	RoleAdmin = "admin"
)

// Account lifecycle statuses.
const (
	// StatusActive indicates an enabled account allowed to authenticate.
	StatusActive = "active"
	// StatusPending indicates a newly registered account awaiting admin approval.
	StatusPending = "pending"
	// StatusDisabled indicates a suspended account blocked from authenticating or calling protected APIs.
	StatusDisabled = "disabled"
)

// Registration modes governed by AccessPolicy.
const (
	// RegistrationOpen allows immediate self-registration as the configured default role.
	RegistrationOpen = "open"
	// RegistrationClosed blocks public self-registration endpoints.
	RegistrationClosed = "closed"
	// RegistrationApproval creates newly registered accounts in StatusPending until approved by an admin.
	RegistrationApproval = "approval"
)

// Capability keys evaluated by authorization middleware.
const (
	// CapCreateQuiz grants permission to author, edit, publish, and import quizzes.
	CapCreateQuiz = "can_create_quiz"
	// CapHostRoom grants permission to host live multiplayer quiz rooms.
	CapHostRoom = "can_host_room"
	// CapPlayPublicSolo grants permission to start solo game sessions against published quizzes.
	CapPlayPublicSolo = "can_play_public_solo"
)

// Network exposure modes configured on server startup and room policies.
const (
	// NetworkModeLAN restricts room joining and QR advertisements to private LAN subnets.
	NetworkModeLAN = "lan"
	// NetworkModePublic exposes rooms and links through the configured public base URL.
	NetworkModePublic = "public"
	// NetworkModeHybrid runs dual LAN + public endpoints with per-room network isolation.
	NetworkModeHybrid = "hybrid"
)

// Room lifecycle statuses persisted on multiplayer rooms.
const (
	// RoomStatusWaiting indicates an open lobby awaiting players and host start.
	RoomStatusWaiting = "waiting"
	// RoomStatusPlaying indicates an active in-progress multiplayer match.
	RoomStatusPlaying = "playing"
	// RoomStatusCompleted indicates a finished multiplayer match with settled rankings.
	RoomStatusCompleted = "completed"
	// RoomStatusClosed indicates a manually closed or terminated room no longer accepting players.
	RoomStatusClosed = "closed"
)

// Navigation modes controlling question progression order during a quiz run.
const (
	// NavSequential delivers one locked question at a time in sequential order.
	NavSequential = "sequential_locked"
	// NavFreeSheet delivers all secret-stripped questions upfront for unrestricted navigation and draft edits.
	NavFreeSheet = "free_sheet"
)

// Reveal timing policies controlling when answer keys and explanations become visible.
const (
	// RevealImmediate reveals grading outcome and explanation right after each submission.
	RevealImmediate = "immediate"
	// RevealOnQuestionEnd defers answer key disclosure until the current question phase closes.
	RevealOnQuestionEnd = "on_question_end"
	// RevealOnGameEnd defers all answer keys and explanations until the session or match completes.
	RevealOnGameEnd = "on_game_end"
)

// Supported question difficulty levels.
const (
	// DifficultyEasy selects standard-weight baseline difficulty.
	DifficultyEasy = "easy"
	// DifficultyMedium selects moderate difficulty with 1.25x scoring multiplier support.
	DifficultyMedium = "medium"
	// DifficultyHard selects high difficulty with 1.5x scoring multiplier support.
	DifficultyHard = "hard"
)

// Room member connection and participation statuses.
const (
	// MemberStatusActive indicates a currently participating room member.
	MemberStatusActive = "active"
	// MemberStatusLeft indicates a member who gracefully departed the room.
	MemberStatusLeft = "left"
	// MemberStatusKicked indicates a member removed by the room host.
	MemberStatusKicked = "kicked"
)

// Canonical localization-neutral quick signal codes used in team_coop matches.
const (
	// TeamSignalSure signals strong teammate confidence on a draft choice.
	TeamSignalSure = "signal_sure"
	// TeamSignalUnsure signals uncertainty requiring teammate discussion.
	TeamSignalUnsure = "signal_unsure"
	// TeamSignalWait signals a request for teammates to hold before locking an answer.
	TeamSignalWait = "signal_wait"
	// TeamSignalAgree signals agreement with the current draft proposal.
	TeamSignalAgree = "signal_agree"
)

// Canonical default team preset keys provisioned when hosting team_coop lobbies.
const (
	// TeamPresetRed identifies the default crimson squad preset.
	TeamPresetRed = "team_red"
	// TeamPresetBlue identifies the default cyan squad preset.
	TeamPresetBlue = "team_blue"
	// TeamPresetYellow identifies the default amber squad preset.
	TeamPresetYellow = "team_yellow"
	// TeamPresetGreen identifies the default emerald squad preset.
	TeamPresetGreen = "team_green"
)

// Practice progress filter modes applied when selecting candidate questions.
const (
	// ReviewAll selects every eligible question in the quiz or selected topics.
	ReviewAll = "all"
	// ReviewWrong selects questions currently recorded in wrong mastery state.
	ReviewWrong = "wrong"
	// ReviewFlagged selects questions bookmarked by the learner.
	ReviewFlagged = "flagged"
	// ReviewWrongOrFlagged selects questions that are either wrong or flagged.
	ReviewWrongOrFlagged = "wrong_or_flagged"
)

// Per-question learner mastery statuses stored in user_question_progress.
const (
	// ProgressStatusUnseen identifies a flagged question without any graded attempt yet.
	ProgressStatusUnseen = "unseen"
	// ProgressStatusWrong identifies a question whose latest graded attempt was not fully correct.
	ProgressStatusWrong = "wrong"
	// ProgressStatusMastered identifies a question whose latest graded attempt was fully correct.
	ProgressStatusMastered = "mastered"
)

// Itemized scoring breakdown component identifiers.
const (
	// ScoringComponentBase represents base points scaled by evaluation correctness ratio.
	ScoringComponentBase = "base"
	// ScoringComponentDifficulty represents bonus points scaled by question difficulty.
	ScoringComponentDifficulty = "difficulty"
	// ScoringComponentSpeed represents response-speed bonus points.
	ScoringComponentSpeed = "speed"
	// ScoringComponentStreak represents consecutive correct answer streak bonus points.
	ScoringComponentStreak = "streak"
	// ScoringComponentPenalty represents wrong-answer score deductions clamped by MinScore.
	ScoringComponentPenalty = "penalty"
)

var legacyTeamSignalAliases = map[string]string{
	TeamSignalSure:   TeamSignalSure,
	TeamSignalUnsure: TeamSignalUnsure,
	TeamSignalWait:   TeamSignalWait,
	TeamSignalAgree:  TeamSignalAgree,
	"chắc chắn":      TeamSignalSure,
	"phân vân":       TeamSignalUnsure,
	"chờ chút":       TeamSignalWait,
	"đồng ý":         TeamSignalAgree,
}

// NormalizeTeamSignal maps canonical team signal keys and legacy localized signal labels to canonical signal_* identifiers.
func NormalizeTeamSignal(raw string) (string, bool) {
	key := strings.TrimSpace(raw)
	if canonical, ok := legacyTeamSignalAliases[strings.ToLower(key)]; ok {
		return canonical, true
	}
	return "", false
}

// DefaultTeamPresets returns a defensive copy of the canonical default team preset keys.
func DefaultTeamPresets() []string {
	return []string{TeamPresetRed, TeamPresetBlue, TeamPresetYellow, TeamPresetGreen}
}

// RolePermissions defines configurable capabilities for a single registered role.
type RolePermissions struct {
	CanCreateQuiz     bool `json:"can_create_quiz"`
	CanHostRoom       bool `json:"can_host_room"`
	CanPlayPublicSolo bool `json:"can_play_public_solo"`
}

// RoleCapabilities maps non-admin registered roles to their permission sets.
type RoleCapabilities struct {
	Player  RolePermissions `json:"player"`
	Creator RolePermissions `json:"creator"`
}

// AccessPolicy defines admin-configurable registration, guest, solo, and role capability rules.
type AccessPolicy struct {
	RegistrationMode      string           `json:"registration_mode"`
	DefaultRegisteredRole string           `json:"default_registered_role"`
	AllowGuestJoin        bool             `json:"allow_guest_join"`
	AllowAnonymousSolo    bool             `json:"allow_anonymous_solo"`
	AllowWanRooms         bool             `json:"allow_wan_rooms"`
	RoleCapabilities      RoleCapabilities `json:"role_capabilities"`
}

// UnmarshalJSON decodes AccessPolicy while keeping AllowWanRooms enabled for legacy JSON rows omitting the field.
func (p *AccessPolicy) UnmarshalJSON(data []byte) error {
	type accessPolicyWire struct {
		RegistrationMode      string           `json:"registration_mode"`
		DefaultRegisteredRole string           `json:"default_registered_role"`
		AllowGuestJoin        bool             `json:"allow_guest_join"`
		AllowAnonymousSolo    bool             `json:"allow_anonymous_solo"`
		AllowWanRooms         *bool            `json:"allow_wan_rooms"`
		RoleCapabilities      RoleCapabilities `json:"role_capabilities"`
	}
	var raw accessPolicyWire
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	allowWan := true
	if raw.AllowWanRooms != nil {
		allowWan = *raw.AllowWanRooms
	}
	*p = AccessPolicy{
		RegistrationMode:      raw.RegistrationMode,
		DefaultRegisteredRole: raw.DefaultRegisteredRole,
		AllowGuestJoin:        raw.AllowGuestJoin,
		AllowAnonymousSolo:    raw.AllowAnonymousSolo,
		AllowWanRooms:         allowWan,
		RoleCapabilities:      raw.RoleCapabilities,
	}
	return nil
}

// DefaultAccessPolicy returns the canonical initial platform access policy.
func DefaultAccessPolicy() AccessPolicy {
	return AccessPolicy{
		RegistrationMode:      RegistrationOpen,
		DefaultRegisteredRole: RolePlayer,
		AllowGuestJoin:        true,
		AllowAnonymousSolo:    true,
		AllowWanRooms:         true,
		RoleCapabilities: RoleCapabilities{
			Player: RolePermissions{
				CanCreateQuiz:     false,
				CanHostRoom:       true,
				CanPlayPublicSolo: true,
			},
			Creator: RolePermissions{
				CanCreateQuiz:     true,
				CanHostRoom:       true,
				CanPlayPublicSolo: true,
			},
		},
	}
}

// EffectiveCapabilities computes the capability map for a role under the current policy.
func (p AccessPolicy) EffectiveCapabilities(role string) map[string]bool {
	switch role {
	case RoleAdmin:
		return map[string]bool{
			CapCreateQuiz:     true,
			CapHostRoom:       true,
			CapPlayPublicSolo: true,
		}
	case RoleCreator:
		return map[string]bool{
			CapCreateQuiz:     p.RoleCapabilities.Creator.CanCreateQuiz,
			CapHostRoom:       p.RoleCapabilities.Creator.CanHostRoom,
			CapPlayPublicSolo: p.RoleCapabilities.Creator.CanPlayPublicSolo,
		}
	case RolePlayer:
		return map[string]bool{
			CapCreateQuiz:     p.RoleCapabilities.Player.CanCreateQuiz,
			CapHostRoom:       p.RoleCapabilities.Player.CanHostRoom,
			CapPlayPublicSolo: p.RoleCapabilities.Player.CanPlayPublicSolo,
		}
	case RoleGuest:
		return map[string]bool{
			CapCreateQuiz:     false,
			CapHostRoom:       false,
			CapPlayPublicSolo: p.AllowAnonymousSolo,
		}
	default:
		return map[string]bool{}
	}
}

// Principal represents the authenticated account or guest identity attached to a request context.
type Principal struct {
	UserID       uuid.UUID       `json:"user_id"`
	Email        string          `json:"email,omitempty"`
	Username     string          `json:"username,omitempty"`
	Role         string          `json:"role"`
	Status       string          `json:"status,omitempty"`
	IsGuest      bool            `json:"is_guest"`
	GuestName    string          `json:"guest_name,omitempty"`
	RoomCode     string          `json:"room_code,omitempty"`
	Capabilities map[string]bool `json:"capabilities"`
}

type principalContextKey struct{}

// IsGuestPrincipal reports whether p represents an authenticated guest or room-scoped guest token.
// A nil anonymous principal returns false.
func (p *Principal) IsGuestPrincipal() bool {
	return p != nil && (p.IsGuest || p.Role == RoleGuest)
}

// RegisteredUUID returns p's persistent user UUID when p is an authenticated non-guest account, or nil otherwise.
func (p *Principal) RegisteredUUID() *uuid.UUID {
	if p == nil || p.IsGuestPrincipal() || p.UserID == uuid.Nil {
		return nil
	}
	uid := p.UserID
	return &uid
}

// ContextWithPrincipal stores principal inside ctx.
func ContextWithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, p)
}

// PrincipalFromContext retrieves the authenticated Principal from ctx, if present.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalContextKey{}).(Principal)
	return p, ok
}

// UserRoleReader resolves the current persisted role of a registered account without cross-module SQL coupling.
type UserRoleReader interface {
	// GetUserRole returns the persisted role string for userID.
	GetUserRole(ctx context.Context, userID uuid.UUID) (string, error)
}

// QuizQuestionSource carries an active authored question loaded from storage when initializing a game or match.
type QuizQuestionSource struct {
	ID           uuid.UUID
	TopicID      *uuid.UUID
	TopicTitle   string
	Type         string
	Content      json.RawMessage
	AnswerSchema json.RawMessage
	Settings     QuestionSettings
	Explanation  string
	OrderIndex   int
}

// QuestionProgressEntry records persisted user mastery and bookmark flags for a single source question.
type QuestionProgressEntry struct {
	Status    string
	IsFlagged bool
}

// QuizSource aggregates quiz header metadata, ordered active questions, and optional learner progress.
type QuizSource struct {
	ID         uuid.UUID
	OwnerID    *uuid.UUID
	Title      string
	Visibility string
	Status     string
	Questions  []QuizQuestionSource
	Progress   map[uuid.UUID]QuestionProgressEntry
}

// QuizSourceReader loads immutable quiz source records and optional user progress across module boundaries.
type QuizSourceReader interface {
	// LoadQuizSource returns quiz metadata, ordered questions, and optional progress for viewerUserID.
	LoadQuizSource(ctx context.Context, quizID uuid.UUID, viewerUserID *uuid.UUID) (QuizSource, error)
}

// SessionRules defines validated mode configuration overrides persisted in game_sessions.rules.
type SessionRules struct {
	QuestionLimit        int      `json:"questionLimit"`
	TopicIDs             []string `json:"topicIds,omitempty"`
	ReviewFilter         string   `json:"reviewFilter"`
	NavigationMode       string   `json:"navigationMode"`
	AllowAnswerChange    bool     `json:"allowAnswerChange"`
	RevealTiming         string   `json:"revealTiming"`
	MaxLives             int      `json:"maxLives"`
	StopOnLastSurvivor   bool     `json:"stopOnLastSurvivor"`
	ShuffleQuestions     bool     `json:"shuffleQuestions"`
	ShuffleOptions       bool     `json:"shuffleOptions"`
	QuestionTimeLimitSec int      `json:"questionTimeLimitSec"`
	GlobalTimeLimitSec   int      `json:"globalTimeLimitSec"`
	SpeedBonusEnabled    bool     `json:"speedBonusEnabled"`
	SpeedBonusMax        int      `json:"speedBonusMax"`
	StreakBonusEnabled   bool     `json:"streakBonusEnabled"`
	StreakStepBonus      int      `json:"streakStepBonus"`
	StreakMaxCap         int      `json:"streakMaxCap"`
	DifficultyMultiplier bool     `json:"difficultyMultiplier"`
	NegativePenalty      int      `json:"negativePenalty"`
	MinScore             int      `json:"minScore"`
	ImmediateFeedback    bool     `json:"immediateFeedback"`
	AllowPause           bool     `json:"allowPause"`
	AllowSkip            bool     `json:"allowSkip"`
}

// ScoreDelta represents a single itemized score contribution in a turn breakdown ledger.
type ScoreDelta struct {
	Component string `json:"component"`
	Delta     int    `json:"delta"`
}

// SessionQuestionSnapshot holds an immutable start-time snapshot of a question inside an active session.
// AnswerSchema must not be serialized into learner-facing PublicQuestionDTO payloads during active play.
type SessionQuestionSnapshot struct {
	ID               uuid.UUID        `json:"id"`
	SessionID        uuid.UUID        `json:"sessionId"`
	SourceQuestionID *uuid.UUID       `json:"sourceQuestionId,omitempty"`
	TopicID          *uuid.UUID       `json:"topicId,omitempty"`
	TopicTitle       string           `json:"topicTitle"`
	OrderIndex       int              `json:"orderIndex"`
	Type             string           `json:"type"`
	PublicContent    json.RawMessage  `json:"publicContent"`
	AnswerSchema     json.RawMessage  `json:"answerSchema"`
	Settings         QuestionSettings `json:"settings"`
	Explanation      string           `json:"explanation"`
}

// PublicQuestionDTO exposes learner-safe question content without AnswerSchema or explanation.
type PublicQuestionDTO struct {
	ID               uuid.UUID        `json:"id"`
	SourceQuestionID *uuid.UUID       `json:"sourceQuestionId,omitempty"`
	TopicID          *uuid.UUID       `json:"topicId,omitempty"`
	TopicTitle       string           `json:"topicTitle"`
	OrderIndex       int              `json:"orderIndex"`
	Type             string           `json:"type"`
	Content          json.RawMessage  `json:"content"`
	Settings         QuestionSettings `json:"settings"`
	IsFlagged        bool             `json:"isFlagged"`
}

// SessionPlayerRecord tracks participant progress, ownership binding, and cumulative score metrics.
type SessionPlayerRecord struct {
	ID              uuid.UUID  `json:"id"`
	SessionID       uuid.UUID  `json:"sessionId"`
	UserID          *uuid.UUID `json:"userId,omitempty"`
	GuestID         *uuid.UUID `json:"guestId,omitempty"`
	DisplayName     string     `json:"displayName"`
	PlayerTokenHash string     `json:"playerTokenHash,omitempty"`
	RemainingLives  int        `json:"remainingLives"`
	Status          string     `json:"status"`
	Score           int        `json:"score"`
	Streak          int        `json:"streak"`
	BestStreak      int        `json:"bestStreak"`
	CorrectCount    int        `json:"correctCount"`
	AnsweredCount   int        `json:"answeredCount"`
	TotalLatencyMs  int64      `json:"totalLatencyMs"`
	JoinedAt        time.Time  `json:"joinedAt"`
}

// PlayerAnswerRecord stores a single immutable idempotent answer, skip, or timeout outcome.
type PlayerAnswerRecord struct {
	ID                uuid.UUID       `json:"id"`
	SessionID         uuid.UUID       `json:"sessionId"`
	SessionQuestionID uuid.UUID       `json:"sessionQuestionId"`
	SessionPlayerID   uuid.UUID       `json:"sessionPlayerId"`
	IdempotencyKey    string          `json:"idempotencyKey"`
	Submission        json.RawMessage `json:"submission"`
	IsCorrect         bool            `json:"isCorrect"`
	CorrectnessRatio  float64         `json:"correctnessRatio"`
	LatencyMs         int             `json:"latencyMs"`
	PointsAwarded     int             `json:"pointsAwarded"`
	ScoreBreakdown    []ScoreDelta    `json:"scoreBreakdown"`
	TimedOut          bool            `json:"timedOut"`
	Skipped           bool            `json:"skipped"`
	AnsweredAt        time.Time       `json:"answeredAt"`
}

// GameResultSummary stores aggregated post-game KPIs in game_results.summary.
type GameResultSummary struct {
	TotalQuestions   int     `json:"totalQuestions"`
	AnsweredCount    int     `json:"answeredCount"`
	CorrectCount     int     `json:"correctCount"`
	PartialCount     int     `json:"partialCount"`
	IncorrectCount   int     `json:"incorrectCount"`
	SkippedCount     int     `json:"skippedCount"`
	TimedOutCount    int     `json:"timedOutCount"`
	UnansweredCount  int     `json:"unansweredCount"`
	Score            int     `json:"score"`
	MaxPossibleScore int     `json:"maxPossibleScore"`
	AccuracyPercent  float64 `json:"accuracyPercent"`
	BestStreak       int     `json:"bestStreak"`
	TotalLatencyMs   int64   `json:"totalLatencyMs"`
	AvgLatencyMs     int     `json:"avgLatencyMs"`
	DurationSec      int     `json:"durationSec"`
	Rank             string  `json:"rank"`
	Eliminated       bool    `json:"eliminated"`
}

// TopicBreakdownItem summarizes accuracy and latency metrics for a single quiz topic.
type TopicBreakdownItem struct {
	TopicID         *uuid.UUID `json:"topicId,omitempty"`
	TopicTitle      string     `json:"topicTitle"`
	TotalQuestions  int        `json:"totalQuestions"`
	AnsweredCount   int        `json:"answeredCount"`
	CorrectCount    int        `json:"correctCount"`
	AccuracyPercent float64    `json:"accuracyPercent"`
	AvgLatencyMs    int        `json:"avgLatencyMs"`
	PointsEarned    int        `json:"pointsEarned"`
}

// PolicyProvider supplies the active AccessPolicy to decoupled modules.
type PolicyProvider interface {
	// Capabilities returns the current live AccessPolicy.
	Capabilities(ctx context.Context) (AccessPolicy, error)
}

// NetworkInfo describes how players and QR codes should construct LAN, public WAN, or hybrid join URLs.
type NetworkInfo struct {
	NetworkMode             string `json:"networkMode"`
	JoinBaseURL             string `json:"joinBaseUrl"`
	NeedsHostIPConfirmation bool   `json:"needsHostIpConfirmation"`
	HostIP                  string `json:"hostIp,omitempty"`
	Port                    int    `json:"port,omitempty"`
	WANEnabled              bool   `json:"wanEnabled"`
	ClientIsPrivateLAN      bool   `json:"clientIsPrivateLan"`
	LANBaseURL              string `json:"lanBaseUrl,omitempty"`
	PublicBaseURL           string `json:"publicBaseUrl,omitempty"`
}

// NetworkInfoProvider supplies active runtime network exposure metadata across module boundaries.
type NetworkInfoProvider interface {
	// NetworkInfo returns the server's current network discovery metadata.
	NetworkInfo() NetworkInfo
}

// PolicyInvalidator clears cached AccessPolicy entries after admin updates.
type PolicyInvalidator interface {
	// InvalidatePolicyCache invalidates any cached AccessPolicy representation.
	InvalidatePolicyCache(ctx context.Context) error
}

// SessionRevoker revokes active user sessions immediately across database and cache stores.
type SessionRevoker interface {
	// RevokeUserSessions revokes all active refresh tokens and marks user access revoked immediately.
	RevokeUserSessions(ctx context.Context, userID uuid.UUID) error
}

// RouteAuth protects HTTP routes with authentication, optional authentication, and permission checks without coupling feature modules.
type RouteAuth interface {
	// RequireAuth verifies the caller's Bearer JWT and active account status.
	RequireAuth(next http.Handler) http.Handler
	// OptionalAuth attaches Principal when a valid Bearer JWT is present and proceeds anonymously otherwise.
	OptionalAuth(next http.Handler) http.Handler
	// RequireRole restricts route access to principals holding one of roles.
	RequireRole(roles ...string) func(http.Handler) http.Handler
	// RequireCapability restricts route access to principals holding the named live capability flag.
	RequireCapability(capKey string) func(http.Handler) http.Handler
}

// Supported MVP question types evaluated by QuestionEngine.
const (
	// QuestionTypeSingleChoice represents a multiple-option single-answer question.
	QuestionTypeSingleChoice = "single_choice"
	// QuestionTypeMultipleChoice represents a multi-select question supporting optional partial credit.
	QuestionTypeMultipleChoice = "multiple_choice"
	// QuestionTypeTrueFalse represents a binary boolean question.
	QuestionTypeTrueFalse = "true_false"
	// QuestionTypeShortAnswer represents a text answer checked against accepted canonical variants.
	QuestionTypeShortAnswer = "short_answer"
	// QuestionTypeFillBlank represents an inline-blank text completion question supporting partial credit.
	QuestionTypeFillBlank = "fill_blank"
	// QuestionTypeMatching represents a left-right pair matching question supporting partial credit.
	QuestionTypeMatching = "matching"
)

// QuestionSettings configures difficulty, scoring, timing, and partial-credit rules for a question.
type QuestionSettings struct {
	Difficulty    string `json:"difficulty"`
	BasePoints    int    `json:"basePoints"`
	TimeLimit     int    `json:"timeLimit"`
	PartialCredit bool   `json:"partialCredit"`
}

// EvaluationResult holds the deterministic grading output for a single learner submission.
type EvaluationResult struct {
	IsCorrect        bool           `json:"isCorrect"`
	CorrectnessRatio float64        `json:"correctnessRatio"`
	CanonicalKey     string         `json:"canonicalKey"`
	Feedback         map[string]any `json:"feedback,omitempty"`
}

// QuestionEngine defines the cross-module contract for validating, projecting, canonicalizing, and scoring questions.
type QuestionEngine interface {
	// ValidateDefinition verifies question content and answer schema invariants for qType.
	ValidateDefinition(qType string, content, answerSchema json.RawMessage) error
	// BuildPublicPayload projects safe question content for learners without exposing answer schema fields.
	BuildPublicPayload(qType string, content json.RawMessage, shuffleSeed int64, shuffleOptions bool) (json.RawMessage, error)
	// Evaluate deterministically grades a learner submission against answerSchema using question settings.
	Evaluate(qType string, answerSchema json.RawMessage, settings QuestionSettings, submission json.RawMessage) (EvaluationResult, error)
	// CanonicalKey computes a deterministic normalized grouping key for live answer analytics.
	CanonicalKey(qType string, submission json.RawMessage) (string, error)
}
