package game

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/testdb"
)

func TestPostgresRepositoryListHistoryExcludesRoomSessions(t *testing.T) {
	pool, _ := testdb.Setup(t, true)
	ctx := context.Background()

	userID := uuid.New()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, username, email, password_hash, role, status)
		VALUES ($1, 'history_iso_user', 'history_iso@example.com', 'hash', 'player', 'active')
	`, userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	roomID := uuid.New()
	if _, err := pool.Exec(ctx, `
		INSERT INTO rooms (id, code, host_user_id, config, status)
		VALUES ($1, 'ISO999', $2, '{}'::jsonb, 'completed')
	`, roomID, userID); err != nil {
		t.Fatalf("insert room: %v", err)
	}

	soloSessionID := uuid.New()
	roomSessionID := uuid.New()
	now := time.Now().UTC()

	if _, err := pool.Exec(ctx, `
		INSERT INTO game_sessions (id, room_id, quiz_title, host_user_id, mode, rules, status, total_questions, started_at, created_at)
		VALUES
			($1, NULL, 'Solo Quiz Alpha', $3, 'classic', '{}'::jsonb, 'completed', 5, $4, $4),
			($2, $5, 'Room Match Beta', $3, 'speed_race', '{}'::jsonb, 'completed', 5, $4, $4)
	`, soloSessionID, roomSessionID, userID, now, roomID); err != nil {
		t.Fatalf("insert sessions: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO session_players (id, session_id, user_id, display_name, score, correct_count, answered_count, status)
		VALUES
			($1, $2, $4, 'History User', 200, 2, 2, 'active'),
			($3, $5, $4, 'History User', 500, 5, 5, 'active')
	`, uuid.New(), soloSessionID, uuid.New(), userID, roomSessionID); err != nil {
		t.Fatalf("insert session players: %v", err)
	}

	repo := NewPostgresRepository(pool)
	history, err := repo.ListHistory(ctx, userID, GameHistoryFilter{Limit: 20})
	if err != nil {
		t.Fatalf("ListHistory failed: %v", err)
	}
	if history.Total != 1 || len(history.Items) != 1 {
		t.Fatalf("expected strictly 1 solo session in ListHistory, got total=%d items=%d", history.Total, len(history.Items))
	}
	if history.Items[0].SessionID != soloSessionID || history.Items[0].QuizTitle != "Solo Quiz Alpha" {
		t.Fatalf("unexpected solo history item returned: %+v", history.Items[0])
	}
}
