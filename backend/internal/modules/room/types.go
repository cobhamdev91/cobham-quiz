// Package room implements server-authoritative realtime multiplayer quiz rooms, teams, and WebSocket fanout.
package room

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

// Supported multiplayer room modes.
const (
	// ModeSpeedRace awards speed-weighted points and advances automatically across participants.
	ModeSpeedRace = "speed_race"
	// ModeOneVsOne pits two contestants head-to-head with forfeit and opponent status tracking.
	ModeOneVsOne = "one_vs_one"
	// ModeLiveQuiz lets the host pace question reveal and advancement interactively.
	ModeLiveQuiz = "live_quiz"
	// ModeTeamCoop groups players into teams under consensus co-op or aggregate battle rules.
	ModeTeamCoop = "team_coop"
)

// Room lifecycle statuses stored on rooms.status.
const (
	// RoomStatusWaiting indicates an open room lobby awaiting host start.
	RoomStatusWaiting = "waiting"
	// RoomStatusPlaying indicates an active in-progress multiplayer session.
	RoomStatusPlaying = "playing"
	// RoomStatusCompleted indicates a finished match with persisted podium results.
	RoomStatusCompleted = "completed"
	// RoomStatusClosed indicates a closed room no longer accepting players or restarts.
	RoomStatusClosed = "closed"
)

// Active match sub-phases tracked in game_sessions.round_phase and Redis hot state.
const (
	// RoundPhaseWaiting precedes initial question delivery.
	RoundPhaseWaiting = "waiting"
	// RoundPhaseQuestionActive marks an active turn accepting submissions until timer expiry or resolution.
	RoundPhaseQuestionActive = "question_active"
	// RoundPhaseQuestionEnded marks post-reveal feedback before advancing to the next question.
	RoundPhaseQuestionEnded = "question_ended"
	// RoundPhaseCompleted marks the terminal match state after the final reveal.
	RoundPhaseCompleted = "completed"
)

// Room member roles and membership states.
const (
	// MemberRoleHost identifies the room owner permitted to configure and moderate the room.
	MemberRoleHost = "host"
	// MemberRolePlayer identifies a standard room contestant.
	MemberRolePlayer = "player"

	// MemberStatusActive indicates a currently participating room member.
	MemberStatusActive = "active"
	// MemberStatusLeft indicates a member who explicitly exited the room.
	MemberStatusLeft = "left"
	// MemberStatusKicked indicates a member banned from rejoining by the host.
	MemberStatusKicked = "kicked"
)

// Team statuses for team_coop survival tracking.
const (
	// TeamStatusActive indicates a team with remaining survival lives or active members.
	TeamStatusActive = "active"
	// TeamStatusEliminated indicates a team eliminated after exhausting survival lives.
	TeamStatusEliminated = "eliminated"
)

// Team co-op policy enums.
const (
	// TeamPolicyConsensusCoop grades a single shared team answer per question.
	TeamPolicyConsensusCoop = "consensus_coop"
	// TeamPolicyAggregateBattle aggregates individual member scores onto team standings.
	TeamPolicyAggregateBattle = "aggregate_battle"

	// ConsensusMajorityVote auto-locks a team answer once strictly over 50% of online members agree.
	ConsensusMajorityVote = "majority_vote"
	// ConsensusCaptainLock requires the designated team captain to lock the final team answer.
	ConsensusCaptainLock = "captain_lock"

	// TeamAggregationSum totals scores across all active team members.
	TeamAggregationSum = "sum"
	// TeamAggregationAvg averages scores across active non-eliminated team members.
	TeamAggregationAvg = "avg"
)

// Network modes supported for LAN IP display & QR links.
const (
	// NetworkModeLAN restricts room joining and QR advertisements to private LAN subnets.
	NetworkModeLAN = contracts.NetworkModeLAN
	// NetworkModePublic exposes rooms and QR join URLs via the configured public endpoint.
	NetworkModePublic = contracts.NetworkModePublic
)

// Canonical WebSocket outbound event identifiers.
const (
	// EventRoomState delivers a full caller-scoped PublicRoomSnapshot.
	EventRoomState = "room:state"
	// EventMemberJoined notifies room participants that a member joined or late-joined.
	EventMemberJoined = "room:member_joined"
	// EventMemberLeft notifies room participants that a member departed.
	EventMemberLeft = "room:member_left"
	// EventRoomKicked informs the target participant that the host removed them.
	EventRoomKicked = "room:kicked"
	// EventTeamUpdate broadcasts revised team rosters and captain assignments.
	EventTeamUpdate = "team:update"
	// EventTeamDraftUpdate syncs live consensus drafts to teammates only.
	EventTeamDraftUpdate = "team:draft_update"
	// EventTeamSignal broadcasts a canonical team quick signal to teammates.
	EventTeamSignal = "team:signal"
	// EventTeamEliminated announces elimination of a team in survival matches.
	EventTeamEliminated = "team:eliminated"
	// EventGameStart signals transition from lobby into an active match session.
	EventGameStart = "game:start"
	// EventQuestionShow delivers the next active PublicQuestionDTO and deadlines.
	EventQuestionShow = "question:show"
	// EventAnswerAccepted confirms acceptance of an individual or team answer submission.
	EventAnswerAccepted = "answer:accepted"
	// EventOpponentStatus notifies 1v1 opponents when the rival submits an answer.
	EventOpponentStatus = "opponent:status"
	// EventAnswerResult delivers personalized post-question grading and explanation payloads.
	EventAnswerResult = "answer:result"
	// EventPlayerEliminated announces player elimination when max lives reach zero.
	EventPlayerEliminated = "player:eliminated"
	// EventLeaderboardUpdate publishes refreshed participant and team standings.
	EventLeaderboardUpdate = "leaderboard:update"
	// EventGameFinish delivers final rankings and post-match analytics.
	EventGameFinish = "game:finish"
	// EventError reports structured validation or permission failures to the caller socket.
	EventError = "error"
	// EventPong replies to client heartbeat pings.
	EventPong = "pong"
)

// Inbound WebSocket action identifiers accepted from room clients.
const (
	// ActionAnswerSubmit submits an individual player response over WebSocket.
	ActionAnswerSubmit = "answer:submit"
	// ActionTeamDraftAnswer records a teammate draft selection during consensus play.
	ActionTeamDraftAnswer = "team:draft_answer"
	// ActionTeamLockAnswer locks the captain's unified team submission.
	ActionTeamLockAnswer = "team:lock_answer"
	// ActionTeamSignal emits a quick teammate confidence or wait signal.
	ActionTeamSignal = "team:signal"
	// ActionHostReveal triggers host reveal during interactive live_quiz mode.
	ActionHostReveal = "host:reveal"
	// ActionHostNext advances to the next question or completes the live_quiz match.
	ActionHostNext = "host:next"
	// ActionHostFinish ends an active match immediately at host request.
	ActionHostFinish = "host:finish"
	// ActionRoomResync requests an immediate fresh PublicRoomSnapshot over WebSocket.
	ActionRoomResync = "room:resync"
	// ActionPing tests WebSocket connection liveness.
	ActionPing = "ping"
)

const (
	// QuestionRevealDelayMs is the automatic pause between reveal and next question in non-live_quiz rooms.
	QuestionRevealDelayMs = 3000
	// DisconnectGraceWindow is the temporary disconnect grace window before dropout/forfeit/failover triggers.
	DisconnectGraceWindow = 10 * time.Second
	// LiveQuizOfflineHostFallback is the safety stall deadline if a live_quiz host disconnects mid-match.
	LiveQuizOfflineHostFallback = 30 * time.Second
)

// TeamConfig holds team_coop specific rules and goals stored inside RoomConfig.
type TeamConfig struct {
	TeamAnswerPolicy   string `json:"teamAnswerPolicy"`
	ConsensusRule      string `json:"consensusRule"`
	TeamAggregation    string `json:"teamAggregation"`
	CoopTargetScore    int    `json:"coopTargetScore,omitempty"`
	CoopTargetAccuracy int    `json:"coopTargetAccuracy,omitempty"`
}

// RoomRules configures per-match mechanics derived cleanly from game.SessionRules plus multiplayer flags.
type RoomRules struct {
	QuestionTimeLimitSec  int      `json:"questionTimeLimitSec"`
	ShuffleQuestions      bool     `json:"shuffleQuestions"`
	ShuffleOptions        bool     `json:"shuffleOptions"`
	QuestionLimit         int      `json:"questionLimit"`
	TopicIDs              []string `json:"topicIds,omitempty"`
	SpeedBonusEnabled     bool     `json:"speedBonusEnabled"`
	SpeedBonusMax         int      `json:"speedBonusMax"`
	StreakBonusEnabled    bool     `json:"streakBonusEnabled"`
	StreakStepBonus       int      `json:"streakStepBonus"`
	StreakMaxCap          int      `json:"streakMaxCap"`
	DifficultyMultiplier  bool     `json:"difficultyMultiplier"`
	NegativePenalty       int      `json:"negativePenalty"`
	MinScore              int      `json:"minScore"`
	MaxLives              int      `json:"maxLives"`
	StopOnLastSurvivor    bool     `json:"stopOnLastSurvivor"`
	EarlyCloseOnAllSubmit bool     `json:"earlyCloseOnAllSubmitted"`
	NavigationMode        string   `json:"navigationMode"`
	RevealTiming          string   `json:"revealTiming"`
}

// ToSessionRules converts RoomRules into contracts.SessionRules so ScoringPipeline and ComputeResultForScope apply identically.
func (r RoomRules) ToSessionRules() contracts.SessionRules {
	return contracts.SessionRules{
		QuestionTimeLimitSec: r.QuestionTimeLimitSec,
		ShuffleQuestions:     r.ShuffleQuestions,
		ShuffleOptions:       r.ShuffleOptions,
		QuestionLimit:        r.QuestionLimit,
		TopicIDs:             r.TopicIDs,
		ReviewFilter:         contracts.ReviewAll,
		SpeedBonusEnabled:    r.SpeedBonusEnabled,
		SpeedBonusMax:        r.SpeedBonusMax,
		StreakBonusEnabled:   r.StreakBonusEnabled,
		StreakStepBonus:      r.StreakStepBonus,
		StreakMaxCap:         r.StreakMaxCap,
		DifficultyMultiplier: r.DifficultyMultiplier,
		NegativePenalty:      r.NegativePenalty,
		MinScore:             r.MinScore,
		MaxLives:             r.MaxLives,
		StopOnLastSurvivor:   r.StopOnLastSurvivor,
		NavigationMode:       r.NavigationMode,
		RevealTiming:         r.RevealTiming,
	}
}

// RoomConfig aggregates rules and optional team co-op configuration persisted as rooms.config JSONB.
type RoomConfig struct {
	Rules      RoomRules  `json:"rules"`
	TeamConfig TeamConfig `json:"teamConfig"`
}

// RoomModeDescriptor documents preset defaults and capabilities returned by room configuration helpers.
type RoomModeDescriptor struct {
	ID            string     `json:"id"`
	DefaultConfig RoomConfig `json:"defaultConfig"`
}

// RoomRecord mirrors persistent row state for the rooms table.
type RoomRecord struct {
	ID               uuid.UUID  `json:"id"`
	Code             string     `json:"code"`
	QuizID           *uuid.UUID `json:"quizId,omitempty"`
	QuizTitle        string     `json:"quizTitle"`
	PasscodeHash     string     `json:"-"`
	HasPasscode      bool       `json:"hasPasscode"`
	NetworkMode      string     `json:"networkMode"`
	HostUserID       *uuid.UUID `json:"hostUserId,omitempty"`
	HostParticipates bool       `json:"hostParticipates"`
	IsLocked         bool       `json:"isLocked"`
	AllowLateJoin    bool       `json:"allowLateJoin"`
	TeamsLocked      bool       `json:"teamsLocked"`
	MaxPlayers       int        `json:"maxPlayers"`
	Mode             string     `json:"mode"`
	Status           string     `json:"status"`
	ActiveSessionID  *uuid.UUID `json:"activeSessionId,omitempty"`
	Config           RoomConfig `json:"config"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

// RoomMemberRecord mirrors persistent & live presence metadata for one participant inside a room.
type RoomMemberRecord struct {
	ID              uuid.UUID  `json:"id"`
	RoomID          uuid.UUID  `json:"roomId"`
	UserID          *uuid.UUID `json:"userId,omitempty"`
	GuestID         *uuid.UUID `json:"guestId,omitempty"`
	DisplayName     string     `json:"displayName"`
	Role            string     `json:"role"`
	Status          string     `json:"status"`
	TeamID          *uuid.UUID `json:"teamId,omitempty"`
	IsReady         bool       `json:"isReady"`
	PlayerTokenHash string     `json:"-"`
	LastSeenFromLAN *bool      `json:"-"`
	Online          bool       `json:"online"`
	LastSeenAt      time.Time  `json:"lastSeenAt"`
	DisconnectedAt  *time.Time `json:"disconnectedAt,omitempty"`
	JoinedAt        time.Time  `json:"joinedAt"`
}

// IsPrivateLAN reports whether the member last joined or connected from a private/loopback LAN IP.
func (m RoomMemberRecord) IsPrivateLAN() bool {
	return m.LastSeenFromLAN == nil || *m.LastSeenFromLAN
}

// RoomTeamRecord tracks a persistent team inside rooms, including team_coop score, streak, and survival lives.
type RoomTeamRecord struct {
	ID              uuid.UUID  `json:"id"`
	RoomID          uuid.UUID  `json:"roomId"`
	Name            string     `json:"name"`
	Color           string     `json:"color"`
	OrderIndex      int        `json:"orderIndex"`
	CaptainMemberID *uuid.UUID `json:"captainMemberId,omitempty"`
	Score           int        `json:"score"`
	Streak          int        `json:"streak"`
	RemainingLives  int        `json:"remainingLives"`
	Status          string     `json:"status"`
	CreatedAt       time.Time  `json:"createdAt"`
}

// RoomSessionRecord stores match-level state inside game_sessions + Redis hot state.
type RoomSessionRecord struct {
	ID                   uuid.UUID  `json:"id"`
	RoomID               uuid.UUID  `json:"roomId"`
	QuizID               *uuid.UUID `json:"quizId,omitempty"`
	QuizTitle            string     `json:"quizTitle"`
	HostUserID           *uuid.UUID `json:"hostUserId,omitempty"`
	Mode                 string     `json:"mode"`
	Rules                RoomConfig `json:"rules"`
	Status               string     `json:"status"`
	RoundPhase           string     `json:"roundPhase"`
	Version              int64      `json:"version"`
	CurrentQuestionIndex int        `json:"currentQuestionIndex"`
	TotalQuestions       int        `json:"totalQuestions"`
	ShuffleSeed          int64      `json:"-"`
	StartedAt            *time.Time `json:"startedAt,omitempty"`
	EndedAt              *time.Time `json:"endedAt,omitempty"`
	QuestionStartedAt    *time.Time `json:"questionStartedAt,omitempty"`
	QuestionDeadlineAt   *time.Time `json:"questionDeadlineAt,omitempty"`
	QuestionEndedAt      *time.Time `json:"questionEndedAt,omitempty"`
	ForfeitedByMemberID  *uuid.UUID `json:"forfeitedByMemberId,omitempty"`
	CreatedAt            time.Time  `json:"createdAt"`
}

// RoomSessionPlayerRecord tracks a contestant's score, streak, accuracy, latency, and lives inside one room match.
type RoomSessionPlayerRecord struct {
	ID             uuid.UUID  `json:"id"`
	SessionID      uuid.UUID  `json:"sessionId"`
	RoomMemberID   *uuid.UUID `json:"roomMemberId,omitempty"`
	UserID         *uuid.UUID `json:"userId,omitempty"`
	GuestID        *uuid.UUID `json:"guestId,omitempty"`
	TeamID         *uuid.UUID `json:"teamId,omitempty"`
	DisplayName    string     `json:"displayName"`
	RemainingLives int        `json:"remainingLives"`
	Status         string     `json:"status"`
	Score          int        `json:"score"`
	Streak         int        `json:"streak"`
	BestStreak     int        `json:"bestStreak"`
	CorrectCount   int        `json:"correctCount"`
	AnsweredCount  int        `json:"answeredCount"`
	TotalLatencyMs int64      `json:"totalLatencyMs"`
	JoinedAt       time.Time  `json:"joinedAt"`
}

// RoomAnswerRecord stores one individual OR team consensus answer row for a session question.
type RoomAnswerRecord struct {
	ID                uuid.UUID              `json:"id"`
	SessionID         uuid.UUID              `json:"sessionId"`
	SessionQuestionID uuid.UUID              `json:"sessionQuestionId"`
	SessionPlayerID   *uuid.UUID             `json:"sessionPlayerId,omitempty"`
	TeamID            *uuid.UUID             `json:"teamId,omitempty"`
	RoomMemberID      *uuid.UUID             `json:"roomMemberId,omitempty"`
	IdempotencyKey    string                 `json:"idempotencyKey"`
	Submission        json.RawMessage        `json:"submission"`
	CanonicalKey      string                 `json:"canonicalKey,omitempty"`
	IsCorrect         bool                   `json:"isCorrect"`
	CorrectnessRatio  float64                `json:"correctnessRatio"`
	LatencyMs         int                    `json:"latencyMs"`
	PointsAwarded     int                    `json:"pointsAwarded"`
	ScoreBreakdown    []contracts.ScoreDelta `json:"scoreBreakdown,omitempty"`
	TimedOut          bool                   `json:"timedOut"`
	AnsweredAt        time.Time              `json:"answeredAt"`
}

// TeamDraftEntry holds a live teammate's selected draft before team consensus locks.
type TeamDraftEntry struct {
	MemberID     uuid.UUID       `json:"memberId"`
	DisplayName  string          `json:"displayName"`
	TeamID       uuid.UUID       `json:"teamId"`
	Submission   json.RawMessage `json:"submission"`
	CanonicalKey string          `json:"canonicalKey"`
	UpdatedAt    time.Time       `json:"updatedAt"`
}

// HotRoomState caches the entire live room, roster, teams, active match, and drafts for zero-read synchronization.
type HotRoomState struct {
	Room      RoomRecord                          `json:"room"`
	Members   []RoomMemberRecord                  `json:"members"`
	Teams     []RoomTeamRecord                    `json:"teams"`
	Session   *RoomSessionRecord                  `json:"session,omitempty"`
	Players   []RoomSessionPlayerRecord           `json:"players,omitempty"`
	Questions []contracts.SessionQuestionSnapshot `json:"questions,omitempty"`
	Answers   []RoomAnswerRecord                  `json:"answers,omitempty"`
	Drafts    map[string][]TeamDraftEntry         `json:"drafts,omitempty"`
}

// RoomDirectoryItem summarizes an unlocked waiting or late-joinable room for GET /api/v1/rooms.
type RoomDirectoryItem struct {
	ID            uuid.UUID  `json:"id"`
	Code          string     `json:"code"`
	QuizID        *uuid.UUID `json:"quizId,omitempty"`
	QuizTitle     string     `json:"quizTitle"`
	Mode          string     `json:"mode"`
	NetworkMode   string     `json:"networkMode"`
	HostName      string     `json:"hostName"`
	Status        string     `json:"status"`
	MemberCount   int        `json:"memberCount"`
	MaxPlayers    int        `json:"maxPlayers"`
	HasPasscode   bool       `json:"hasPasscode"`
	AllowLateJoin bool       `json:"allowLateJoin"`
	CreatedAt     time.Time  `json:"createdAt"`
}

// RoomDirectoryFilter filters public room directory queries.
type RoomDirectoryFilter struct {
	Status         string
	PrivateLANOnly *bool
	Limit          int
	Offset         int
}

// RoomDirectoryResult represents a paginated room directory response.
type RoomDirectoryResult struct {
	Items  []RoomDirectoryItem `json:"items"`
	Total  int64               `json:"total"`
	Limit  int                 `json:"limit"`
	Offset int                 `json:"offset"`
}

// NetworkJoinInfo provides structured LAN/Public share URLs and editable host-IP confirmation state.
type NetworkJoinInfo struct {
	NetworkMode             string `json:"networkMode"`
	JoinBaseURL             string `json:"joinBaseUrl"`
	JoinURL                 string `json:"joinUrl"`
	LANJoinURL              string `json:"lanJoinUrl,omitempty"`
	PublicJoinURL           string `json:"publicJoinUrl,omitempty"`
	NeedsHostIPConfirmation bool   `json:"needsHostIpConfirmation"`
	HostIP                  string `json:"hostIp,omitempty"`
	Port                    int    `json:"port,omitempty"`
}

// PublicLeaderboardEntry summarizes a ranked contestant for realtime podium/HUD rendering.
type PublicLeaderboardEntry struct {
	Rank           int        `json:"rank"`
	MemberID       uuid.UUID  `json:"memberId"`
	DisplayName    string     `json:"displayName"`
	TeamID         *uuid.UUID `json:"teamId,omitempty"`
	Score          int        `json:"score"`
	Streak         int        `json:"streak"`
	BestStreak     int        `json:"bestStreak"`
	RemainingLives int        `json:"remainingLives"`
	Status         string     `json:"status"`
	CorrectCount   int        `json:"correctCount"`
	AnsweredCount  int        `json:"answeredCount"`
	TotalLatencyMs int64      `json:"totalLatencyMs"`
	HasSubmitted   bool       `json:"hasSubmitted"`
}

// PublicTeamLeaderboardEntry summarizes a ranked team for team_coop matches.
type PublicTeamLeaderboardEntry struct {
	Rank           int       `json:"rank"`
	TeamID         uuid.UUID `json:"teamId"`
	Name           string    `json:"name"`
	Color          string    `json:"color"`
	Score          int       `json:"score"`
	Streak         int       `json:"streak"`
	RemainingLives int       `json:"remainingLives"`
	Status         string    `json:"status"`
	MemberCount    int       `json:"memberCount"`
	SubmittedCount int       `json:"submittedCount"`
}

// PublicRoomSnapshot is the secret-stripped room + live round view returned over REST and room:state WS events.
type PublicRoomSnapshot struct {
	ServerTime        time.Time                    `json:"serverTime"`
	Room              RoomRecord                   `json:"room"`
	Members           []RoomMemberRecord           `json:"members"`
	Teams             []RoomTeamRecord             `json:"teams"`
	CurrentMember     *RoomMemberRecord            `json:"currentMember,omitempty"`
	RequiresPasscode  bool                         `json:"requiresPasscode,omitempty"`
	Session           *RoomSessionRecord           `json:"session,omitempty"`
	CurrentQuestion   *contracts.PublicQuestionDTO `json:"currentQuestion,omitempty"`
	Leaderboard       []PublicLeaderboardEntry     `json:"leaderboard,omitempty"`
	TeamLeaderboard   []PublicTeamLeaderboardEntry `json:"teamLeaderboard,omitempty"`
	TeamDrafts        []TeamDraftEntry             `json:"teamDrafts,omitempty"`
	SubmittedCount    int                          `json:"submittedCount"`
	ActivePlayerCount int                          `json:"activePlayerCount"`
	MySubmitted       bool                         `json:"mySubmitted"`
	LastReveal        *QuestionRevealPayload       `json:"lastReveal,omitempty"`
	NetworkInfo       NetworkJoinInfo              `json:"networkInfo"`
}

// OptionHistogramItem reports how many participants picked one option key on live_quiz reveal.
type OptionHistogramItem struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

// QuestionRevealPayload carries authoritative answer resolution emitted in answer:result & stored on snapshot.
type QuestionRevealPayload struct {
	QuestionIndex  int                    `json:"questionIndex"`
	QuestionID     uuid.UUID              `json:"questionId"`
	Explanation    string                 `json:"explanation,omitempty"`
	AnswerSchema   json.RawMessage        `json:"answerSchema,omitempty"`
	OptionCounts   []OptionHistogramItem  `json:"optionCounts,omitempty"`
	YourResult     *MemberQuestionOutcome `json:"yourResult,omitempty"`
	TeamOutcome    *TeamQuestionOutcome   `json:"teamOutcome,omitempty"`
	NextQuestionAt *time.Time             `json:"nextQuestionAt,omitempty"`
}

// MemberQuestionOutcome reports a player's outcome for a revealed question.
type MemberQuestionOutcome struct {
	MemberID         uuid.UUID              `json:"memberId"`
	IsCorrect        bool                   `json:"isCorrect"`
	CorrectnessRatio float64                `json:"correctnessRatio"`
	PointsDelta      int                    `json:"pointsDelta"`
	ScoreBreakdown   []contracts.ScoreDelta `json:"scoreBreakdown,omitempty"`
	NewScore         int                    `json:"newScore"`
	NewStreak        int                    `json:"newStreak"`
	RemainingLives   int                    `json:"remainingLives"`
	Eliminated       bool                   `json:"eliminated"`
	TimedOut         bool                   `json:"timedOut"`
}

// TeamQuestionOutcome reports unified team consensus scoring when a consensus_coop turn resolves.
type TeamQuestionOutcome struct {
	TeamID           uuid.UUID              `json:"teamId"`
	LockedBy         string                 `json:"lockedBy"`
	Submission       json.RawMessage        `json:"submission,omitempty"`
	IsCorrect        bool                   `json:"isCorrect"`
	CorrectnessRatio float64                `json:"correctnessRatio"`
	PointsDelta      int                    `json:"pointsDelta"`
	ScoreBreakdown   []contracts.ScoreDelta `json:"scoreBreakdown,omitempty"`
	NewScore         int                    `json:"newScore"`
	NewStreak        int                    `json:"newStreak"`
	RemainingLives   int                    `json:"remainingLives"`
	Eliminated       bool                   `json:"eliminated"`
}

// RoomQuestionReviewItem renders one post-match question breakdown on the room result screen.
type RoomQuestionReviewItem struct {
	QuestionID       uuid.UUID             `json:"questionId"`
	OrderIndex       int                   `json:"orderIndex"`
	Type             string                `json:"type"`
	TopicTitle       string                `json:"topicTitle,omitempty"`
	Content          json.RawMessage       `json:"content"`
	AnswerSchema     json.RawMessage       `json:"answerSchema"`
	Explanation      string                `json:"explanation,omitempty"`
	OptionCounts     []OptionHistogramItem `json:"optionCounts,omitempty"`
	YourSubmission   json.RawMessage       `json:"yourSubmission,omitempty"`
	IsCorrect        *bool                 `json:"isCorrect,omitempty"`
	CorrectnessRatio *float64              `json:"correctnessRatio,omitempty"`
	PointsAwarded    int                   `json:"pointsAwarded"`
	LatencyMs        int                   `json:"latencyMs"`
	TimedOut         bool                  `json:"timedOut"`
}

// RoomResultDetail returns final rankings, team standings, co-op targets, viewer breakdown, and question reviews.
type RoomResultDetail struct {
	RoomID              uuid.UUID                      `json:"roomId"`
	RoomCode            string                         `json:"roomCode"`
	SessionID           uuid.UUID                      `json:"sessionId"`
	QuizTitle           string                         `json:"quizTitle"`
	Mode                string                         `json:"mode"`
	HostParticipates    bool                           `json:"hostParticipates"`
	CompletedAt         time.Time                      `json:"completedAt"`
	ForfeitedByMemberID *uuid.UUID                     `json:"forfeitedByMemberId,omitempty"`
	CoopTargetMet       *bool                          `json:"coopTargetMet,omitempty"`
	Summary             contracts.GameResultSummary    `json:"summary"`
	Rankings            []PublicLeaderboardEntry       `json:"rankings"`
	TeamRankings        []PublicTeamLeaderboardEntry   `json:"teamRankings,omitempty"`
	TopicBreakdown      []contracts.TopicBreakdownItem `json:"topicBreakdown"`
	QuestionReviews     []RoomQuestionReviewItem       `json:"questionReviews"`
}

// RoomHistoryItem summarizes one past multiplayer match attended by an authenticated user.
type RoomHistoryItem struct {
	RoomID         uuid.UUID  `json:"roomId"`
	RoomCode       string     `json:"roomCode"`
	SessionID      uuid.UUID  `json:"sessionId"`
	QuizID         *uuid.UUID `json:"quizId,omitempty"`
	QuizTitle      string     `json:"quizTitle"`
	Mode           string     `json:"mode"`
	Status         string     `json:"status"`
	Score          int        `json:"score"`
	RankPosition   int        `json:"rankPosition"`
	TotalPlayers   int        `json:"totalPlayers"`
	CorrectCount   int        `json:"correctCount"`
	AnsweredCount  int        `json:"answeredCount"`
	TotalQuestions int        `json:"totalQuestions"`
	StartedAt      *time.Time `json:"startedAt,omitempty"`
	EndedAt        *time.Time `json:"endedAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
}

// RoomHistoryResult paginates a user's past multiplayer matches.
type RoomHistoryResult struct {
	Items  []RoomHistoryItem `json:"items"`
	Total  int64             `json:"total"`
	Limit  int               `json:"limit"`
	Offset int               `json:"offset"`
}

// RoomAuthResponse returns room snapshot + newly issued member + opaque member token.
type RoomAuthResponse struct {
	Room        PublicRoomSnapshot `json:"room"`
	Member      RoomMemberRecord   `json:"member"`
	MemberToken string             `json:"memberToken"`
}

// CreateRoomInput captures parameters for POST /api/v1/rooms.
type CreateRoomInput struct {
	QuizID           uuid.UUID       `json:"quizId"`
	Mode             string          `json:"mode"`
	Config           json.RawMessage `json:"config,omitempty"`
	Passcode         string          `json:"passcode,omitempty"`
	NetworkMode      string          `json:"networkMode,omitempty"`
	HostParticipates *bool           `json:"hostParticipates,omitempty"`
	AllowLateJoin    *bool           `json:"allowLateJoin,omitempty"`
	MaxPlayers       int             `json:"maxPlayers,omitempty"`
	DisplayName      string          `json:"displayName,omitempty"`
}

// JoinRoomInput captures parameters for POST /api/v1/rooms/join.
type JoinRoomInput struct {
	Code        string `json:"code"`
	Nickname    string `json:"nickname"`
	Passcode    string `json:"passcode,omitempty"`
	MemberToken string `json:"memberToken,omitempty"`
}

// UpdateRoomInput captures waiting-room edits via PATCH /api/v1/rooms/{id}.
type UpdateRoomInput struct {
	QuizID           *uuid.UUID      `json:"quizId,omitempty"`
	Mode             *string         `json:"mode,omitempty"`
	Config           json.RawMessage `json:"config,omitempty"`
	Passcode         *string         `json:"passcode,omitempty"`
	ClearPasscode    bool            `json:"clearPasscode,omitempty"`
	NetworkMode      *string         `json:"networkMode,omitempty"`
	HostParticipates *bool           `json:"hostParticipates,omitempty"`
	AllowLateJoin    *bool           `json:"allowLateJoin,omitempty"`
	MaxPlayers       *int            `json:"maxPlayers,omitempty"`
}

// LockRoomInput toggles lobby gates via POST /api/v1/rooms/{id}/lock.
type LockRoomInput struct {
	IsLocked      *bool `json:"isLocked,omitempty"`
	AllowLateJoin *bool `json:"allowLateJoin,omitempty"`
	TeamsLocked   *bool `json:"teamsLocked,omitempty"`
}

// ManageTeamsInput performs team actions via POST /api/v1/rooms/{id}/teams.
type ManageTeamsInput struct {
	Action   string     `json:"action"`
	TeamID   *uuid.UUID `json:"teamId,omitempty"`
	MemberID *uuid.UUID `json:"memberId,omitempty"`
	Name     string     `json:"name,omitempty"`
	Color    string     `json:"color,omitempty"`
	Count    int        `json:"count,omitempty"`
}

// SubmitRoomAnswerInput captures POST /api/v1/rooms/{id}/answers or WS answer:submit.
type SubmitRoomAnswerInput struct {
	QuestionID     uuid.UUID       `json:"questionId"`
	IdempotencyKey string          `json:"idempotencyKey"`
	Submission     json.RawMessage `json:"submission"`
}

// SubmitTeamDraftInput captures POST /api/v1/rooms/{id}/team-draft or WS team:draft_answer.
type SubmitTeamDraftInput struct {
	QuestionID uuid.UUID       `json:"questionId"`
	Submission json.RawMessage `json:"submission"`
}

// LockTeamAnswerInput captures POST /api/v1/rooms/{id}/team-lock or WS team:lock_answer.
type LockTeamAnswerInput struct {
	QuestionID     uuid.UUID       `json:"questionId"`
	IdempotencyKey string          `json:"idempotencyKey"`
	Submission     json.RawMessage `json:"submission,omitempty"`
}

// WSEnvelope wraps every outbound server-to-client WebSocket event and Redis PubSub message.
type WSEnvelope struct {
	Event          string     `json:"event"`
	Version        int64      `json:"version"`
	RoomID         uuid.UUID  `json:"roomId"`
	SessionID      *uuid.UUID `json:"sessionId,omitempty"`
	Sequence       int64      `json:"sequence"`
	ServerTime     time.Time  `json:"serverTime"`
	Payload        any        `json:"payload"`
	TargetTeamID   *uuid.UUID `json:"-"`
	TargetMemberID *uuid.UUID `json:"-"`
	IncludeHost    bool       `json:"-"`
}

// WSInboundFrame parses incoming client-to-server WebSocket action frames.
type WSInboundFrame struct {
	Action  string          `json:"action"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// CallerIsPrivateLAN checks verified request net context (defaults true when invoked outside HTTP middleware).
func CallerIsPrivateLAN(ctx context.Context) bool {
	if netInfo, ok := httpx.NetInfoFromContext(ctx); ok {
		return netInfo.IsPrivateLAN
	}
	return true
}

func ensureRoomLANAccess(ctx context.Context, rm RoomRecord) error {
	if rm.NetworkMode == NetworkModeLAN && !CallerIsPrivateLAN(ctx) {
		return apperr.Forbidden(apperr.ErrRoomLANOnly, nil)
	}
	return nil
}

func ensureGuestRoomScope(caller *contracts.Principal, rm RoomRecord) error {
	if caller != nil && caller.IsGuestPrincipal() && caller.RoomCode != "" &&
		!strings.EqualFold(strings.TrimSpace(caller.RoomCode), rm.Code) {
		return apperr.Forbidden(apperr.ErrForbidden, map[string]any{"reason": "guest_room_scope"})
	}
	return nil
}

// ComputeJoinInfo derives normalized room join URL metadata from detected base URL and host confirmation status.
func ComputeJoinInfo(networkMode, joinBaseURL, hostIP string, port int, needsConfirm bool, code string) NetworkJoinInfo {
	if networkMode == NetworkModePublic {
		return ComputeRoomJoinInfo(NetworkModePublic, "", joinBaseURL, hostIP, port, false, code)
	}
	return ComputeRoomJoinInfo(NetworkModeLAN, joinBaseURL, "", hostIP, port, needsConfirm, code)
}

// ComputeRoomJoinInfo builds dual-aware per-room invite URLs matching the room's configured LAN or Public WAN mode.
func ComputeRoomJoinInfo(roomNetMode, lanBaseURL, publicBaseURL, hostIP string, port int, needsLANConfirm bool, code string) NetworkJoinInfo {
	if roomNetMode == "" {
		roomNetMode = NetworkModeLAN
	}
	relURL := "/rooms/" + code
	lanURL := ""
	if lanBaseURL != "" {
		lanURL = lanBaseURL + relURL
	}
	pubURL := ""
	if publicBaseURL != "" {
		pubURL = publicBaseURL + relURL
	}

	if roomNetMode == NetworkModePublic {
		primaryBase := publicBaseURL
		primaryURL := pubURL
		if primaryURL == "" {
			primaryURL = relURL
		}
		return NetworkJoinInfo{
			NetworkMode:             NetworkModePublic,
			JoinBaseURL:             primaryBase,
			JoinURL:                 primaryURL,
			LANJoinURL:              lanURL,
			PublicJoinURL:           pubURL,
			NeedsHostIPConfirmation: false,
			HostIP:                  hostIP,
			Port:                    port,
		}
	}

	primaryURL := lanURL
	if primaryURL == "" {
		primaryURL = relURL
	}
	return NetworkJoinInfo{
		NetworkMode:             NetworkModeLAN,
		JoinBaseURL:             lanBaseURL,
		JoinURL:                 primaryURL,
		LANJoinURL:              lanURL,
		NeedsHostIPConfirmation: needsLANConfirm,
		HostIP:                  hostIP,
		Port:                    port,
	}
}
