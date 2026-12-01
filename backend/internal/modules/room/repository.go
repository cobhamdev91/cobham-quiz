package room

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/game"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/system"
)

// QuizSourceLoader reuses the game module's quiz + active questions loader without duplicating SQL.
type QuizSourceLoader interface {
	LoadQuizSource(ctx context.Context, quizID uuid.UUID, userID *uuid.UUID) (game.QuizSource, error)
}

// SystemProvider exposes access policies and LAN/Public join URL detection from the system module.
type SystemProvider interface {
	Capabilities(ctx context.Context) (system.AccessPolicy, error)
	NetworkInfo() system.NetworkInfo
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
	Summary        game.GameResultSummary
	TopicBreakdown []game.TopicBreakdownItem
	CreatedAt      time.Time
}

// RoomMutationPlan describes targeted database mutations produced inside Repository.MutateRoom.
type RoomMutationPlan struct {
	UpdateRoom           bool
	UpsertMembers        []RoomMemberRecord
	UpsertTeams          []RoomTeamRecord
	DeleteTeamIDs        []uuid.UUID
	CreateSession        *RoomSessionRecord
	SessionQuestions     []game.SessionQuestionSnapshot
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
	Questions      []game.SessionQuestionSnapshot
	Answers        []RoomAnswerRecord
	TopicBreakdown []game.TopicBreakdownItem
}

// Repository defines durable storage operations for multiplayer rooms, teams, live sessions, and history.
type Repository interface {
	ListOpenRooms(ctx context.Context, callerUserID *uuid.UUID, filter RoomDirectoryFilter) (RoomDirectoryResult, error)
	ListActivePlayingRoomIDs(ctx context.Context) ([]uuid.UUID, error)
	CreateRoom(ctx context.Context, room RoomRecord, hostMember RoomMemberRecord, initialTeams []RoomTeamRecord) error
	ResolveRoomIDByCode(ctx context.Context, code string) (uuid.UUID, error)
	GetRoomState(ctx context.Context, roomID uuid.UUID) (HotRoomState, error)
	MutateRoom(ctx context.Context, roomID uuid.UUID, fn func(state *HotRoomState) (*RoomMutationPlan, error)) (HotRoomState, error)
	LoadSessionResult(ctx context.Context, roomID uuid.UUID, sessionID *uuid.UUID) (LoadedRoomResult, error)
	ListRoomHistory(ctx context.Context, userID uuid.UUID, filter RoomHistoryFilter) (RoomHistoryResult, error)
	GetUserRole(ctx context.Context, userID uuid.UUID) (string, error)
}
