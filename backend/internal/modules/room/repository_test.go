package room_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/room"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/seed"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database"
	platformredis "github.com/cobhamdev91/cobham-quiz/backend/internal/platform/redis"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/testdb"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

func TestPostgresRepositoryCreateMutateConsensusAndHistory(t *testing.T) {
	pool, _ := testdb.Setup(t, true)
	ctx := context.Background()
	q := database.NewQueries(pool)
	if _, err := seed.Run(ctx, q); err != nil {
		t.Fatalf("seed.Run: %v", err)
	}

	hostID := uuid.New()
	quizID := uuid.New()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, username, email, password_hash, role, status)
		VALUES ($1, 'room_repo_host', 'room_repo@example.com', 'hash', 'creator', 'active')
	`, hostID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	var catID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM quiz_categories LIMIT 1`).Scan(&catID); err != nil {
		t.Fatalf("select seeded category: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO quizzes (id, owner_id, category_id, title, slug, visibility, status)
		VALUES ($1, $2, $3, 'PG Room Quiz', 'pg-room-quiz', 'public', 'published')
	`, quizID, hostID, catID); err != nil {
		t.Fatalf("insert quiz: %v", err)
	}

	repo := room.NewPostgresRepository(pool)
	now := time.Now().UTC().Truncate(time.Millisecond)
	roomID := uuid.New()
	hostMemberID := uuid.New()
	teamRedID := uuid.New()

	cfg, hp, late, maxP, err := room.NormalizeRoomConfig(room.ModeTeamCoop, nil, nil, nil, 16)
	if err != nil {
		t.Fatalf("NormalizeRoomConfig: %v", err)
	}

	rm := room.RoomRecord{
		ID:               roomID,
		Code:             "TEAM99",
		QuizID:           &quizID,
		NetworkMode:      room.NetworkModeLAN,
		HostUserID:       &hostID,
		HostParticipates: hp,
		AllowLateJoin:    late,
		MaxPlayers:       maxP,
		Mode:             room.ModeTeamCoop,
		Status:           room.RoomStatusWaiting,
		Config:           cfg,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	hostMember := room.RoomMemberRecord{
		ID:          hostMemberID,
		RoomID:      roomID,
		UserID:      &hostID,
		DisplayName: "Captain Host",
		Role:        room.MemberRoleHost,
		Status:      room.MemberStatusActive,
		TeamID:      &teamRedID,
		LastSeenAt:  now,
		JoinedAt:    now,
	}
	teamRed := room.RoomTeamRecord{
		ID:              teamRedID,
		RoomID:          roomID,
		Name:            contracts.TeamPresetRed,
		Color:           "#DC2626",
		OrderIndex:      0,
		CaptainMemberID: &hostMemberID,
		RemainingLives:  2,
		Status:          room.TeamStatusActive,
		CreatedAt:       now,
	}

	if err := repo.CreateRoom(ctx, rm, hostMember, []room.RoomTeamRecord{teamRed}); err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}

	resolvedID, err := repo.ResolveRoomIDByCode(ctx, "team99")
	if err != nil || resolvedID != roomID {
		t.Fatalf("ResolveRoomIDByCode failed: id=%v err=%v", resolvedID, err)
	}

	dir, err := repo.ListOpenRooms(ctx, &hostID, room.RoomDirectoryFilter{Limit: 10})
	if err != nil || dir.Total != 1 || dir.Items[0].Code != "TEAM99" {
		t.Fatalf("unexpected ListOpenRooms: %+v err=%v", dir, err)
	}

	// Simulate starting match + writing unified team consensus answer (session_player_id IS NULL)
	sessionID := uuid.New()
	qID := uuid.New()
	spID := uuid.New()
	_, err = repo.MutateRoom(ctx, roomID, func(st *room.HotRoomState) (*room.RoomMutationPlan, error) {
		st.Room.Status = room.RoomStatusPlaying
		st.Room.ActiveSessionID = &sessionID
		st.Room.UpdatedAt = now.Add(time.Second)

		sess := &room.RoomSessionRecord{
			ID:             sessionID,
			RoomID:         roomID,
			QuizID:         &quizID,
			QuizTitle:      "PG Room Quiz",
			HostUserID:     &hostID,
			Mode:           room.ModeTeamCoop,
			Rules:          cfg,
			Status:         "completed",
			RoundPhase:     room.RoundPhaseCompleted,
			Version:        2,
			TotalQuestions: 1,
			StartedAt:      &now,
			EndedAt:        &now,
			CreatedAt:      now,
		}
		st.Session = sess
		sq := contracts.SessionQuestionSnapshot{
			ID:            qID,
			SessionID:     sessionID,
			OrderIndex:    0,
			Type:          "single_choice",
			PublicContent: json.RawMessage(`{"prompt":"2+2?"}`),
			AnswerSchema:  json.RawMessage(`{"correctKey":"4"}`),
		}
		sp := room.RoomSessionPlayerRecord{
			ID:            spID,
			SessionID:     sessionID,
			RoomMemberID:  &hostMemberID,
			UserID:        &hostID,
			TeamID:        &teamRedID,
			DisplayName:   "Captain Host",
			Score:         120,
			CorrectCount:  1,
			AnsweredCount: 1,
			JoinedAt:      now,
		}
		ans := room.RoomAnswerRecord{
			ID:                uuid.New(),
			SessionID:         sessionID,
			SessionQuestionID: qID,
			SessionPlayerID:   nil, // consensus team row!
			TeamID:            &teamRedID,
			IdempotencyKey:    "team-consensus-1",
			Submission:        json.RawMessage(`{"selectedKey":"4"}`),
			IsCorrect:         true,
			CorrectnessRatio:  1,
			PointsAwarded:     120,
			AnsweredAt:        now,
		}
		return &room.RoomMutationPlan{
			UpdateRoom:           true,
			CreateSession:        sess,
			SessionQuestions:     []contracts.SessionQuestionSnapshot{sq},
			UpsertSessionPlayers: []room.RoomSessionPlayerRecord{sp},
			UpsertAnswers:        []room.RoomAnswerRecord{ans},
		}, nil
	})
	if err != nil {
		t.Fatalf("MutateRoom consensus answer: %v", err)
	}

	loaded, err := repo.LoadSessionResult(ctx, roomID, &sessionID)
	if err != nil {
		t.Fatalf("LoadSessionResult: %v", err)
	}
	if len(loaded.Answers) != 1 || loaded.Answers[0].SessionPlayerID != nil || *loaded.Answers[0].TeamID != teamRedID {
		t.Fatalf("expected consensus team answer row preserved cleanly, got %+v", loaded.Answers)
	}

	hist, err := repo.ListRoomHistory(ctx, hostID, room.RoomHistoryFilter{Limit: 10})
	if err != nil || hist.Total != 1 || hist.Items[0].RoomCode != "TEAM99" {
		t.Fatalf("unexpected ListRoomHistory: %+v err=%v", hist, err)
	}

	// Verify RealtimeBroker persists reveal + presence across separate broker instances sharing Redis!
	redisURL := os.Getenv("TEST_REDIS_URL")
	if redisURL != "" {
		rdb, rErr := platformredis.NewClient(redisURL)
		if rErr != nil {
			t.Fatalf("connect redis: %v", rErr)
		}
		defer func() { _ = rdb.Close() }()

		brokerA := room.NewRealtimeBroker(rdb, nil, nil)
		brokerB := room.NewRealtimeBroker(rdb, nil, nil)

		rev := room.QuestionRevealPayload{
			QuestionIndex: 0,
			QuestionID:    qID,
			Explanation:   "4 = 2 + 2",
			AnswerSchema:  json.RawMessage(`{"correctKey":"4"}`),
		}
		brokerA.SaveReveal(roomID, sessionID, 0, rev)
		gotRev, ok := brokerB.GetReveal(roomID, sessionID, 0)
		if !ok || gotRev.Explanation != rev.Explanation {
			t.Fatalf("expected cross-broker GetReveal via Redis, got ok=%v rev=%+v", ok, gotRev)
		}

		dropAt := now.Add(-15 * time.Second)
		brokerA.SetPresence(roomID, hostMemberID, false, &dropAt, dropAt)
		enriched := []room.RoomMemberRecord{{ID: hostMemberID, Status: room.MemberStatusActive, Online: true}}
		brokerB.EnrichMembers(roomID, enriched)
		if enriched[0].Online || enriched[0].DisconnectedAt == nil {
			t.Fatalf("expected cross-broker presence offline + disconnectedAt via Redis, got %+v", enriched[0])
		}
	}

	// Verify ListOpenRooms PrivateLANOnly directory filtering & exact Total count in Postgres.
	boolPtr := func(v bool) *bool { return &v }
	pubRoomID := uuid.New()
	pubRoom := room.RoomRecord{
		ID:               pubRoomID,
		Code:             "PUBWAN",
		QuizID:           &quizID,
		NetworkMode:      room.NetworkModePublic,
		HostUserID:       &hostID,
		HostParticipates: true,
		AllowLateJoin:    true,
		MaxPlayers:       10,
		Mode:             room.ModeSpeedRace,
		Status:           room.RoomStatusWaiting,
		Config:           cfg,
		CreatedAt:        now.Add(2 * time.Second),
		UpdatedAt:        now.Add(2 * time.Second),
	}
	pubHostMember := room.RoomMemberRecord{
		ID:          uuid.New(),
		RoomID:      pubRoomID,
		UserID:      &hostID,
		DisplayName: "Pub Host",
		Role:        room.MemberRoleHost,
		Status:      room.MemberStatusActive,
		LastSeenAt:  now.Add(2 * time.Second),
		JoinedAt:    now.Add(2 * time.Second),
	}
	if err := repo.CreateRoom(ctx, pubRoom, pubHostMember, nil); err != nil {
		t.Fatalf("CreateRoom PUBWAN: %v", err)
	}
	lanRoom2ID := uuid.New()
	lanRoom2 := pubRoom
	lanRoom2.ID = lanRoom2ID
	lanRoom2.Code = "LANRM2"
	lanRoom2.NetworkMode = room.NetworkModeLAN
	lanHostMember2 := pubHostMember
	lanHostMember2.ID = uuid.New()
	lanHostMember2.RoomID = lanRoom2ID
	if err := repo.CreateRoom(ctx, lanRoom2, lanHostMember2, nil); err != nil {
		t.Fatalf("CreateRoom LANRM2: %v", err)
	}

	wanDir, err := repo.ListOpenRooms(ctx, nil, room.RoomDirectoryFilter{
		Limit:          10,
		PrivateLANOnly: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("ListOpenRooms WAN filter: %v", err)
	}
	if wanDir.Total != 1 || len(wanDir.Items) != 1 || wanDir.Items[0].Code != "PUBWAN" || wanDir.Items[0].NetworkMode != room.NetworkModePublic {
		t.Fatalf("expected strictly 1 public room PUBWAN for WAN directory, got total=%d items=%+v", wanDir.Total, wanDir.Items)
	}
	lanDir, err := repo.ListOpenRooms(ctx, nil, room.RoomDirectoryFilter{
		Limit:          10,
		PrivateLANOnly: boolPtr(true),
	})
	if err != nil || lanDir.Total != 2 || len(lanDir.Items) != 2 {
		t.Fatalf("expected 2 open rooms (PUBWAN + LANRM2) in LAN directory, got total=%d err=%v", lanDir.Total, err)
	}
}
