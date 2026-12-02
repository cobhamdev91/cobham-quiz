package room

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

// QuizSourceLoader aliases contracts.QuizSourceReader so room loads quizzes through the shared boundary port.
type QuizSourceLoader = contracts.QuizSourceReader

// SystemProvider exposes access policies and LAN/Public join URL detection across module boundaries.
type SystemProvider interface {
	contracts.PolicyProvider
	contracts.NetworkInfoProvider
}

// RoomHistoryFilter filters authenticated multiplayer history queries.
type RoomHistoryFilter struct {
	Mode   string
	Limit  int
	Offset int
}

// GameResultRecord holds final persisted game_results JSON documents for a completed room match.
type GameResultRecord struct {
	SessionID      uuid.UUID
	Summary        contracts.GameResultSummary
	TopicBreakdown []contracts.TopicBreakdownItem
	CreatedAt      time.Time
}

// RoomMutationPlan describes targeted database mutations produced inside Repository.MutateRoom.
type RoomMutationPlan struct {
	UpdateRoom           bool
	UpsertMembers        []RoomMemberRecord
	UpsertTeams          []RoomTeamRecord
	DeleteTeamIDs        []uuid.UUID
	CreateSession        *RoomSessionRecord
	SessionQuestions     []contracts.SessionQuestionSnapshot
	UpdateSession        bool
	UpsertSessionPlayers []RoomSessionPlayerRecord
	UpsertAnswers        []RoomAnswerRecord
	InsertScoreEvents    []ScoreEventRecord
	SaveResult           *GameResultRecord
}

// ScoreEventRecord captures an atomic point change audit row written to score_events.
type ScoreEventRecord struct {
	ID                uuid.UUID
	SessionID         uuid.UUID
	SessionPlayerID   *uuid.UUID
	TeamID            *uuid.UUID
	SessionQuestionID *uuid.UUID
	PointsDelta       int
	Reason            string
	Metadata          []byte
	CreatedAt         time.Time
}

// LoadedRoomResult bundles complete historical or active match records used to build RoomResultDetail.
type LoadedRoomResult struct {
	Room           RoomRecord
	Session        RoomSessionRecord
	Members        []RoomMemberRecord
	Teams          []RoomTeamRecord
	Players        []RoomSessionPlayerRecord
	Questions      []contracts.SessionQuestionSnapshot
	Answers        []RoomAnswerRecord
	TopicBreakdown []contracts.TopicBreakdownItem
}

// Repository defines durable storage operations for multiplayer rooms, teams, live sessions, and history.
type Repository interface {
	// ListOpenRooms returns browsable open or late-joinable rooms matching filter.
	ListOpenRooms(ctx context.Context, callerUserID *uuid.UUID, filter RoomDirectoryFilter) (RoomDirectoryResult, error)
	// ListActivePlayingRoomIDs returns active playing room IDs for periodic deadline reconciliation.
	ListActivePlayingRoomIDs(ctx context.Context) ([]uuid.UUID, error)
	// CreateRoom persists a newly created room, initial host member, and default teams atomically.
	CreateRoom(ctx context.Context, room RoomRecord, hostMember RoomMemberRecord, initialTeams []RoomTeamRecord) error
	// ResolveRoomIDByCode resolves a UUID string or case-insensitive room code to its persistent room UUID.
	ResolveRoomIDByCode(ctx context.Context, code string) (uuid.UUID, error)
	// GetRoomState loads the current HotRoomState snapshot for roomID.
	GetRoomState(ctx context.Context, roomID uuid.UUID) (HotRoomState, error)
	// MutateRoom locks the room row, invokes fn on fresh state, and persists the resulting plan atomically.
	MutateRoom(ctx context.Context, roomID uuid.UUID, fn func(state *HotRoomState) (*RoomMutationPlan, error)) (HotRoomState, error)
	// LoadSessionResult loads full room and session records needed to render RoomResultDetail.
	LoadSessionResult(ctx context.Context, roomID uuid.UUID, sessionID *uuid.UUID) (LoadedRoomResult, error)
	// ListRoomHistory returns paginated multiplayer match history for userID.
	ListRoomHistory(ctx context.Context, userID uuid.UUID, filter RoomHistoryFilter) (RoomHistoryResult, error)
}
