package room

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

type pgQueryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// PostgresRepository implements durable transactional room and multiplayer match persistence using pgxpool.Pool.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository constructs a PostgresRepository backed by pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// ListOpenRooms returns unlocked waiting/late-joinable rooms (plus any active rooms caller participates in).
func (r *PostgresRepository) ListOpenRooms(ctx context.Context, callerUserID *uuid.UUID, filter RoomDirectoryFilter) (RoomDirectoryResult, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}
	statusFilter := strings.TrimSpace(filter.Status)

	var callerVal any
	if callerUserID != nil && *callerUserID != uuid.Nil {
		callerVal = *callerUserID
	}
	wanPublicOnly := filter.PrivateLANOnly != nil && !*filter.PrivateLANOnly

	var total int64
	if err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM rooms r
		WHERE r.status IN ('waiting', 'playing')
		  AND ($1 = '' OR r.status = $1)
		  AND ($3 = false OR r.network_mode = 'public')
		  AND (
		      (r.is_locked = false AND (r.status = 'waiting' OR r.allow_late_join = true))
		      OR ($2::uuid IS NOT NULL AND EXISTS (
		          SELECT 1 FROM room_members rm
		          WHERE rm.room_id = r.id AND rm.user_id = $2::uuid AND rm.status = 'active'
		      ))
		  )
	`, statusFilter, callerVal, wanPublicOnly).Scan(&total); err != nil {
		return RoomDirectoryResult{}, apperr.Internal(err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT
			r.id,
			r.code,
			r.quiz_id,
			COALESCE(q.title, ''),
			r.mode,
			r.network_mode,
			COALESCE((
				SELECT rm_h.display_name FROM room_members rm_h
				WHERE rm_h.room_id = r.id AND rm_h.role = 'host' AND rm_h.status = 'active'
				LIMIT 1
			), u.username, ''),
			r.status,
			(SELECT COUNT(*) FROM room_members rm_c WHERE rm_c.room_id = r.id AND rm_c.status = 'active'),
			r.max_players,
			(r.passcode_hash <> ''),
			r.allow_late_join,
			r.created_at
		FROM rooms r
		LEFT JOIN quizzes q ON q.id = r.quiz_id
		LEFT JOIN users u ON u.id = r.host_user_id
		WHERE r.status IN ('waiting', 'playing')
		  AND ($1 = '' OR r.status = $1)
		  AND ($3 = false OR r.network_mode = 'public')
		  AND (
		      (r.is_locked = false AND (r.status = 'waiting' OR r.allow_late_join = true))
		      OR ($2::uuid IS NOT NULL AND EXISTS (
		          SELECT 1 FROM room_members rm
		          WHERE rm.room_id = r.id AND rm.user_id = $2::uuid AND rm.status = 'active'
		      ))
		  )
		ORDER BY (r.status = 'waiting') DESC, r.created_at DESC
		LIMIT $4 OFFSET $5
	`, statusFilter, callerVal, wanPublicOnly, limit, offset)
	if err != nil {
		return RoomDirectoryResult{}, apperr.Internal(err)
	}
	defer rows.Close()

	items := make([]RoomDirectoryItem, 0, limit)
	for rows.Next() {
		var item RoomDirectoryItem
		if err := rows.Scan(
			&item.ID,
			&item.Code,
			&item.QuizID,
			&item.QuizTitle,
			&item.Mode,
			&item.NetworkMode,
			&item.HostName,
			&item.Status,
			&item.MemberCount,
			&item.MaxPlayers,
			&item.HasPasscode,
			&item.AllowLateJoin,
			&item.CreatedAt,
		); err != nil {
			return RoomDirectoryResult{}, apperr.Internal(err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return RoomDirectoryResult{}, apperr.Internal(err)
	}
	return RoomDirectoryResult{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	}, nil
}

// ListActivePlayingRoomIDs returns all room IDs currently in playing state for deadline reconciliation.
func (r *PostgresRepository) ListActivePlayingRoomIDs(ctx context.Context) ([]uuid.UUID, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id FROM rooms WHERE status = 'playing' ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, apperr.Internal(err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// CreateRoom persists a newly created room, host member, and any preset teams atomically.
func (r *PostgresRepository) CreateRoom(ctx context.Context, room RoomRecord, hostMember RoomMemberRecord, initialTeams []RoomTeamRecord) error {
	cfgRaw, err := json.Marshal(room.Config)
	if err != nil {
		return apperr.Internal(err)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO rooms (
			id, code, quiz_id, passcode_hash, network_mode, host_user_id,
			host_participates, is_locked, allow_late_join, teams_locked,
			max_players, mode, status, active_session_id, config, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
	`, room.ID, room.Code, room.QuizID, room.PasscodeHash, room.NetworkMode, room.HostUserID,
		room.HostParticipates, room.IsLocked, room.AllowLateJoin, room.TeamsLocked,
		room.MaxPlayers, room.Mode, room.Status, room.ActiveSessionID, cfgRaw, room.CreatedAt, room.UpdatedAt,
	); err != nil {
		return apperr.Internal(err)
	}

	if len(initialTeams) > 0 {
		if err := upsertTeamsTx(ctx, tx, initialTeams); err != nil {
			return err
		}
	}
	if err := upsertMembersTx(ctx, tx, []RoomMemberRecord{hostMember}); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

// ResolveRoomIDByCode resolves a case-insensitive room invite code or UUID to room ID.
func (r *PostgresRepository) ResolveRoomIDByCode(ctx context.Context, idOrCode string) (uuid.UUID, error) {
	trimmed := strings.TrimSpace(idOrCode)
	if uid, err := uuid.Parse(trimmed); err == nil {
		var found uuid.UUID
		err = r.pool.QueryRow(ctx, `SELECT id FROM rooms WHERE id = $1`, uid).Scan(&found)
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, apperr.New(apperr.ErrRoomNotFound, 404, nil)
		}
		if err != nil {
			return uuid.Nil, apperr.Internal(err)
		}
		return found, nil
	}
	var id uuid.UUID
	err := r.pool.QueryRow(ctx, `SELECT id FROM rooms WHERE UPPER(code) = UPPER($1)`, trimmed).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, apperr.New(apperr.ErrRoomNotFound, 404, nil)
	}
	if err != nil {
		return uuid.Nil, apperr.Internal(err)
	}
	return id, nil
}

// GetRoomState loads full non-locked HotRoomState from PostgreSQL.
func (r *PostgresRepository) GetRoomState(ctx context.Context, roomID uuid.UUID) (HotRoomState, error) {
	return loadHotRoomState(ctx, r.pool, roomID, false)
}

// MutateRoom locks the target room row inside a transaction, runs fn on fresh state, and persists changed entities.
func (r *PostgresRepository) MutateRoom(ctx context.Context, roomID uuid.UUID, fn func(state *HotRoomState) (*RoomMutationPlan, error)) (HotRoomState, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return HotRoomState{}, apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	state, err := loadHotRoomState(ctx, tx, roomID, true)
	if err != nil {
		return HotRoomState{}, err
	}

	plan, err := fn(&state)
	if err != nil {
		return HotRoomState{}, err
	}

	if plan != nil {
		if err := applyMutationPlanTx(ctx, tx, &state, plan); err != nil {
			return HotRoomState{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return HotRoomState{}, apperr.Internal(err)
	}
	return state, nil
}

// LoadSessionResult loads full historical or active session data required for RoomResultDetail.
func (r *PostgresRepository) LoadSessionResult(ctx context.Context, roomID uuid.UUID, sessionID *uuid.UUID) (LoadedRoomResult, error) {
	state, err := loadHotRoomState(ctx, r.pool, roomID, false)
	if err != nil {
		return LoadedRoomResult{}, err
	}

	var targetID uuid.UUID
	if sessionID != nil && *sessionID != uuid.Nil {
		targetID = *sessionID
	} else if state.Room.ActiveSessionID != nil {
		targetID = *state.Room.ActiveSessionID
	} else {
		err = r.pool.QueryRow(ctx, `
			SELECT id FROM game_sessions
			WHERE room_id = $1
			ORDER BY (status = 'completed') DESC, created_at DESC
			LIMIT 1
		`, roomID).Scan(&targetID)
		if errors.Is(err, pgx.ErrNoRows) {
			return LoadedRoomResult{}, apperr.NotFound(map[string]any{"resource": "room_result"})
		}
		if err != nil {
			return LoadedRoomResult{}, apperr.Internal(err)
		}
	}

	sess, players, questions, answers, err := loadSessionBundle(ctx, r.pool, targetID)
	if err != nil {
		return LoadedRoomResult{}, err
	}
	if sess.RoomID != roomID {
		return LoadedRoomResult{}, apperr.NotFound(map[string]any{"resource": "room_result"})
	}

	var breakdown []contracts.TopicBreakdownItem
	var rawBreakdown []byte
	err = r.pool.QueryRow(ctx, `SELECT topic_breakdown FROM game_results WHERE session_id = $1`, targetID).Scan(&rawBreakdown)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return LoadedRoomResult{}, apperr.Internal(err)
	}
	if err == nil && len(rawBreakdown) > 0 && string(rawBreakdown) != "null" {
		if err := json.Unmarshal(rawBreakdown, &breakdown); err != nil {
			return LoadedRoomResult{}, apperr.Internal(err)
		}
	}

	return LoadedRoomResult{
		Room:           state.Room,
		Session:        sess,
		Members:        state.Members,
		Teams:          state.Teams,
		Players:        players,
		Questions:      questions,
		Answers:        answers,
		TopicBreakdown: breakdown,
	}, nil
}

// ListRoomHistory returns paginated completed/active multiplayer match history for an authenticated user.
func (r *PostgresRepository) ListRoomHistory(ctx context.Context, userID uuid.UUID, filter RoomHistoryFilter) (RoomHistoryResult, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}
	mode := strings.TrimSpace(filter.Mode)

	var total int64
	if err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM game_sessions gs
		JOIN session_players sp ON sp.session_id = gs.id AND sp.user_id = $1
		WHERE gs.room_id IS NOT NULL
		  AND ($2 = '' OR gs.mode = $2)
	`, userID, mode).Scan(&total); err != nil {
		return RoomHistoryResult{}, apperr.Internal(err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT
			gs.room_id,
			COALESCE(r.code, ''),
			gs.id,
			gs.quiz_id,
			gs.quiz_title,
			gs.mode,
			gs.status,
			sp.score,
			COALESCE(1 + (
				SELECT COUNT(*) FROM session_players sp2
				WHERE sp2.session_id = gs.id AND sp2.score > sp.score
			), 1),
			COALESCE((SELECT COUNT(*) FROM session_players sp3 WHERE sp3.session_id = gs.id), 1),
			sp.correct_count,
			sp.answered_count,
			gs.total_questions,
			gs.started_at,
			gs.ended_at,
			gs.created_at
		FROM game_sessions gs
		JOIN session_players sp ON sp.session_id = gs.id AND sp.user_id = $1
		LEFT JOIN rooms r ON r.id = gs.room_id
		WHERE gs.room_id IS NOT NULL
		  AND ($2 = '' OR gs.mode = $2)
		ORDER BY gs.created_at DESC
		LIMIT $3 OFFSET $4
	`, userID, mode, limit, offset)
	if err != nil {
		return RoomHistoryResult{}, apperr.Internal(err)
	}
	defer rows.Close()

	items := make([]RoomHistoryItem, 0, limit)
	for rows.Next() {
		var item RoomHistoryItem
		if err := rows.Scan(
			&item.RoomID,
			&item.RoomCode,
			&item.SessionID,
			&item.QuizID,
			&item.QuizTitle,
			&item.Mode,
			&item.Status,
			&item.Score,
			&item.RankPosition,
			&item.TotalPlayers,
			&item.CorrectCount,
			&item.AnsweredCount,
			&item.TotalQuestions,
			&item.StartedAt,
			&item.EndedAt,
			&item.CreatedAt,
		); err != nil {
			return RoomHistoryResult{}, apperr.Internal(err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return RoomHistoryResult{}, apperr.Internal(err)
	}
	return RoomHistoryResult{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	}, nil
}

func loadHotRoomState(ctx context.Context, q pgQueryer, roomID uuid.UUID, forUpdate bool) (HotRoomState, error) {
	lockClause := ""
	if forUpdate {
		lockClause = " FOR UPDATE OF r"
	}
	var (
		room   RoomRecord
		cfgRaw []byte
	)
	err := q.QueryRow(ctx, `
		SELECT
			r.id, r.code, r.quiz_id, COALESCE(qz.title, ''), r.passcode_hash, r.network_mode,
			r.host_user_id, r.host_participates, r.is_locked, r.allow_late_join, r.teams_locked,
			r.max_players, r.mode, r.status, r.active_session_id, r.config, r.created_at, r.updated_at
		FROM rooms r
		LEFT JOIN quizzes qz ON qz.id = r.quiz_id
		WHERE r.id = $1`+lockClause, roomID).Scan(
		&room.ID, &room.Code, &room.QuizID, &room.QuizTitle, &room.PasscodeHash, &room.NetworkMode,
		&room.HostUserID, &room.HostParticipates, &room.IsLocked, &room.AllowLateJoin, &room.TeamsLocked,
		&room.MaxPlayers, &room.Mode, &room.Status, &room.ActiveSessionID, &cfgRaw, &room.CreatedAt, &room.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return HotRoomState{}, apperr.New(apperr.ErrRoomNotFound, 404, nil)
	}
	if err != nil {
		return HotRoomState{}, apperr.Internal(err)
	}
	room.HasPasscode = room.PasscodeHash != ""
	if len(cfgRaw) > 0 && string(cfgRaw) != "null" {
		if err := json.Unmarshal(cfgRaw, &room.Config); err != nil {
			return HotRoomState{}, apperr.Internal(err)
		}
	}

	mRows, err := q.Query(ctx, `
		SELECT id, room_id, user_id, guest_id, display_name, role, status, team_id, is_ready, player_token_hash, last_seen_at, joined_at
		FROM room_members
		WHERE room_id = $1
		ORDER BY joined_at ASC
	`, roomID)
	if err != nil {
		return HotRoomState{}, apperr.Internal(err)
	}
	defer mRows.Close()
	members := make([]RoomMemberRecord, 0, 8)
	for mRows.Next() {
		var m RoomMemberRecord
		if err := mRows.Scan(
			&m.ID, &m.RoomID, &m.UserID, &m.GuestID, &m.DisplayName,
			&m.Role, &m.Status, &m.TeamID, &m.IsReady, &m.PlayerTokenHash, &m.LastSeenAt, &m.JoinedAt,
		); err != nil {
			return HotRoomState{}, apperr.Internal(err)
		}
		members = append(members, m)
	}
	if err := mRows.Err(); err != nil {
		return HotRoomState{}, apperr.Internal(err)
	}

	tRows, err := q.Query(ctx, `
		SELECT id, room_id, name, color, order_index, captain_member_id, score, streak, remaining_lives, status, created_at
		FROM teams
		WHERE room_id = $1
		ORDER BY order_index ASC, created_at ASC
	`, roomID)
	if err != nil {
		return HotRoomState{}, apperr.Internal(err)
	}
	defer tRows.Close()
	teams := make([]RoomTeamRecord, 0, 4)
	for tRows.Next() {
		var tm RoomTeamRecord
		if err := tRows.Scan(
			&tm.ID, &tm.RoomID, &tm.Name, &tm.Color, &tm.OrderIndex,
			&tm.CaptainMemberID, &tm.Score, &tm.Streak, &tm.RemainingLives, &tm.Status, &tm.CreatedAt,
		); err != nil {
			return HotRoomState{}, apperr.Internal(err)
		}
		teams = append(teams, tm)
	}
	if err := tRows.Err(); err != nil {
		return HotRoomState{}, apperr.Internal(err)
	}

	state := HotRoomState{
		Room:    room,
		Members: members,
		Teams:   teams,
		Drafts:  make(map[string][]TeamDraftEntry),
	}

	if room.ActiveSessionID != nil {
		sess, players, questions, answers, err := loadSessionBundle(ctx, q, *room.ActiveSessionID)
		if err != nil {
			return HotRoomState{}, err
		}
		state.Session = &sess
		state.Players = players
		state.Questions = questions
		state.Answers = answers
	}

	return state, nil
}

func loadSessionBundle(ctx context.Context, q pgQueryer, sessionID uuid.UUID) (
	RoomSessionRecord, []RoomSessionPlayerRecord, []contracts.SessionQuestionSnapshot, []RoomAnswerRecord, error,
) {
	var (
		sess     RoomSessionRecord
		roomID   *uuid.UUID
		rulesRaw []byte
	)
	err := q.QueryRow(ctx, `
		SELECT
			id, room_id, quiz_id, quiz_title, host_user_id, mode, rules, status,
			round_phase, version, current_question_index, total_questions, shuffle_seed,
			started_at, ended_at, question_started_at, question_deadline_at, question_ended_at,
			forfeited_by_member_id, created_at
		FROM game_sessions
		WHERE id = $1
	`, sessionID).Scan(
		&sess.ID, &roomID, &sess.QuizID, &sess.QuizTitle, &sess.HostUserID, &sess.Mode, &rulesRaw, &sess.Status,
		&sess.RoundPhase, &sess.Version, &sess.CurrentQuestionIndex, &sess.TotalQuestions, &sess.ShuffleSeed,
		&sess.StartedAt, &sess.EndedAt, &sess.QuestionStartedAt, &sess.QuestionDeadlineAt, &sess.QuestionEndedAt,
		&sess.ForfeitedByMemberID, &sess.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return RoomSessionRecord{}, nil, nil, nil, apperr.NotFound(map[string]any{"resource": "session"})
	}
	if err != nil {
		return RoomSessionRecord{}, nil, nil, nil, apperr.Internal(err)
	}
	if roomID != nil {
		sess.RoomID = *roomID
	}
	if len(rulesRaw) > 0 && string(rulesRaw) != "null" {
		if err := json.Unmarshal(rulesRaw, &sess.Rules); err != nil {
			return RoomSessionRecord{}, nil, nil, nil, apperr.Internal(err)
		}
	}

	pRows, err := q.Query(ctx, `
		SELECT id, session_id, room_member_id, user_id, guest_id, team_id, display_name,
			remaining_lives, status, score, streak, best_streak, correct_count, answered_count, total_latency_ms, joined_at
		FROM session_players
		WHERE session_id = $1
		ORDER BY joined_at ASC
	`, sessionID)
	if err != nil {
		return RoomSessionRecord{}, nil, nil, nil, apperr.Internal(err)
	}
	defer pRows.Close()
	var players []RoomSessionPlayerRecord
	for pRows.Next() {
		var p RoomSessionPlayerRecord
		if err := pRows.Scan(
			&p.ID, &p.SessionID, &p.RoomMemberID, &p.UserID, &p.GuestID, &p.TeamID, &p.DisplayName,
			&p.RemainingLives, &p.Status, &p.Score, &p.Streak, &p.BestStreak, &p.CorrectCount, &p.AnsweredCount, &p.TotalLatencyMs, &p.JoinedAt,
		); err != nil {
			return RoomSessionRecord{}, nil, nil, nil, apperr.Internal(err)
		}
		players = append(players, p)
	}
	if err := pRows.Err(); err != nil {
		return RoomSessionRecord{}, nil, nil, nil, apperr.Internal(err)
	}

	qRows, err := q.Query(ctx, `
		SELECT id, session_id, source_question_id, topic_id, topic_title, order_index,
			type, content, answer_schema, settings, explanation
		FROM session_questions
		WHERE session_id = $1
		ORDER BY order_index ASC
	`, sessionID)
	if err != nil {
		return RoomSessionRecord{}, nil, nil, nil, apperr.Internal(err)
	}
	defer qRows.Close()
	var questions []contracts.SessionQuestionSnapshot
	for qRows.Next() {
		var sq contracts.SessionQuestionSnapshot
		var settingsRaw []byte
		if err := qRows.Scan(
			&sq.ID, &sq.SessionID, &sq.SourceQuestionID, &sq.TopicID, &sq.TopicTitle, &sq.OrderIndex,
			&sq.Type, &sq.PublicContent, &sq.AnswerSchema, &settingsRaw, &sq.Explanation,
		); err != nil {
			return RoomSessionRecord{}, nil, nil, nil, apperr.Internal(err)
		}
		if len(settingsRaw) > 0 && string(settingsRaw) != "null" {
			if err := json.Unmarshal(settingsRaw, &sq.Settings); err != nil {
				return RoomSessionRecord{}, nil, nil, nil, apperr.Internal(err)
			}
		}
		questions = append(questions, sq)
	}
	if err := qRows.Err(); err != nil {
		return RoomSessionRecord{}, nil, nil, nil, apperr.Internal(err)
	}

	aRows, err := q.Query(ctx, `
		SELECT pa.id, pa.session_id, pa.session_question_id, pa.session_player_id, pa.team_id, sp.room_member_id,
			pa.idempotency_key, pa.submission, pa.is_correct, pa.correctness_ratio, pa.latency_ms, pa.points_awarded,
			pa.score_breakdown, pa.timed_out, pa.answered_at
		FROM player_answers pa
		LEFT JOIN session_players sp ON sp.id = pa.session_player_id
		WHERE pa.session_id = $1
		ORDER BY pa.answered_at ASC
	`, sessionID)
	if err != nil {
		return RoomSessionRecord{}, nil, nil, nil, apperr.Internal(err)
	}
	defer aRows.Close()
	var answers []RoomAnswerRecord
	for aRows.Next() {
		var (
			ans   RoomAnswerRecord
			bdRaw []byte
		)
		if err := aRows.Scan(
			&ans.ID, &ans.SessionID, &ans.SessionQuestionID, &ans.SessionPlayerID, &ans.TeamID, &ans.RoomMemberID,
			&ans.IdempotencyKey, &ans.Submission, &ans.IsCorrect, &ans.CorrectnessRatio, &ans.LatencyMs, &ans.PointsAwarded,
			&bdRaw, &ans.TimedOut, &ans.AnsweredAt,
		); err != nil {
			return RoomSessionRecord{}, nil, nil, nil, apperr.Internal(err)
		}
		if len(bdRaw) > 0 && string(bdRaw) != "null" {
			if err := json.Unmarshal(bdRaw, &ans.ScoreBreakdown); err != nil {
				return RoomSessionRecord{}, nil, nil, nil, apperr.Internal(err)
			}
		}
		answers = append(answers, ans)
	}
	if err := aRows.Err(); err != nil {
		return RoomSessionRecord{}, nil, nil, nil, apperr.Internal(err)
	}
	return sess, players, questions, answers, nil
}

func applyMutationPlanTx(ctx context.Context, tx pgQueryer, state *HotRoomState, plan *RoomMutationPlan) error {
	if len(plan.DeleteTeamIDs) > 0 {
		for _, tid := range plan.DeleteTeamIDs {
			if _, err := tx.Exec(ctx, `DELETE FROM teams WHERE id = $1 AND room_id = $2`, tid, state.Room.ID); err != nil {
				return apperr.Internal(err)
			}
		}
	}

	if len(plan.UpsertTeams) > 0 {
		if err := upsertTeamsTx(ctx, tx, plan.UpsertTeams); err != nil {
			return err
		}
	}

	if len(plan.UpsertMembers) > 0 {
		if err := upsertMembersTx(ctx, tx, plan.UpsertMembers); err != nil {
			return err
		}
	}

	if plan.CreateSession != nil {
		sess := plan.CreateSession
		rulesRaw, err := json.Marshal(sess.Rules)
		if err != nil {
			return apperr.Internal(err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO game_sessions (
				id, quiz_id, room_id, host_user_id, mode, rules, status,
				quiz_title, version, current_question_index, total_questions, shuffle_seed,
				question_started_at, question_deadline_at, round_phase, question_ended_at,
				forfeited_by_member_id, started_at, ended_at, created_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
		`, sess.ID, sess.QuizID, sess.RoomID, sess.HostUserID, sess.Mode, rulesRaw, sess.Status,
			sess.QuizTitle, sess.Version, sess.CurrentQuestionIndex, sess.TotalQuestions, sess.ShuffleSeed,
			sess.QuestionStartedAt, sess.QuestionDeadlineAt, sess.RoundPhase, sess.QuestionEndedAt,
			sess.ForfeitedByMemberID, sess.StartedAt, sess.EndedAt, sess.CreatedAt,
		); err != nil {
			return apperr.Internal(err)
		}
		for _, sq := range plan.SessionQuestions {
			sRaw, err := json.Marshal(sq.Settings)
			if err != nil {
				return apperr.Internal(err)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO session_questions (
					id, session_id, source_question_id, topic_id, topic_title,
					order_index, type, content, answer_schema, settings, explanation
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
			`, sq.ID, sq.SessionID, sq.SourceQuestionID, sq.TopicID, sq.TopicTitle,
				sq.OrderIndex, sq.Type, sq.PublicContent, sq.AnswerSchema, sRaw, sq.Explanation,
			); err != nil {
				return apperr.Internal(err)
			}
		}
	} else if plan.UpdateSession && state.Session != nil {
		sess := state.Session
		rulesRaw, err := json.Marshal(sess.Rules)
		if err != nil {
			return apperr.Internal(err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE game_sessions
			SET status = $2,
				rules = $3,
				version = $4,
				current_question_index = $5,
				question_started_at = $6,
				question_deadline_at = $7,
				round_phase = $8,
				question_ended_at = $9,
				forfeited_by_member_id = $10,
				ended_at = $11
			WHERE id = $1
		`, sess.ID, sess.Status, rulesRaw, sess.Version, sess.CurrentQuestionIndex,
			sess.QuestionStartedAt, sess.QuestionDeadlineAt, sess.RoundPhase,
			sess.QuestionEndedAt, sess.ForfeitedByMemberID, sess.EndedAt,
		); err != nil {
			return apperr.Internal(err)
		}
	}

	if plan.UpdateRoom {
		cfgRaw, err := json.Marshal(state.Room.Config)
		if err != nil {
			return apperr.Internal(err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE rooms
			SET quiz_id = $2,
				passcode_hash = $3,
				network_mode = $4,
				host_user_id = $5,
				host_participates = $6,
				is_locked = $7,
				allow_late_join = $8,
				teams_locked = $9,
				max_players = $10,
				mode = $11,
				status = $12,
				active_session_id = $13,
				config = $14,
				updated_at = $15
			WHERE id = $1
		`, state.Room.ID, state.Room.QuizID, state.Room.PasscodeHash, state.Room.NetworkMode,
			state.Room.HostUserID, state.Room.HostParticipates, state.Room.IsLocked,
			state.Room.AllowLateJoin, state.Room.TeamsLocked, state.Room.MaxPlayers,
			state.Room.Mode, state.Room.Status, state.Room.ActiveSessionID, cfgRaw, state.Room.UpdatedAt,
		); err != nil {
			return apperr.Internal(err)
		}
	}

	if len(plan.UpsertSessionPlayers) > 0 {
		for _, p := range plan.UpsertSessionPlayers {
			if _, err := tx.Exec(ctx, `
				INSERT INTO session_players (
					id, session_id, room_member_id, user_id, guest_id, team_id, display_name,
					remaining_lives, status, score, streak, best_streak, correct_count, answered_count, total_latency_ms, joined_at
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
				ON CONFLICT (id) DO UPDATE SET
					team_id = EXCLUDED.team_id,
					display_name = EXCLUDED.display_name,
					remaining_lives = EXCLUDED.remaining_lives,
					status = EXCLUDED.status,
					score = EXCLUDED.score,
					streak = EXCLUDED.streak,
					best_streak = EXCLUDED.best_streak,
					correct_count = EXCLUDED.correct_count,
					answered_count = EXCLUDED.answered_count,
					total_latency_ms = EXCLUDED.total_latency_ms
			`, p.ID, p.SessionID, p.RoomMemberID, p.UserID, p.GuestID, p.TeamID, p.DisplayName,
				p.RemainingLives, p.Status, p.Score, p.Streak, p.BestStreak, p.CorrectCount, p.AnsweredCount, p.TotalLatencyMs, p.JoinedAt,
			); err != nil {
				return apperr.Internal(err)
			}
		}
	}

	if len(plan.UpsertAnswers) > 0 {
		for _, ans := range plan.UpsertAnswers {
			bdRaw, err := json.Marshal(ans.ScoreBreakdown)
			if err != nil {
				return apperr.Internal(err)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO player_answers (
					id, session_id, session_question_id, session_player_id, team_id,
					idempotency_key, submission, is_correct, correctness_ratio,
					latency_ms, points_awarded, score_breakdown, timed_out, skipped, answered_at
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,false,$14)
				ON CONFLICT (session_id, idempotency_key) DO NOTHING
			`, ans.ID, ans.SessionID, ans.SessionQuestionID, ans.SessionPlayerID, ans.TeamID,
				ans.IdempotencyKey, ans.Submission, ans.IsCorrect, ans.CorrectnessRatio,
				ans.LatencyMs, ans.PointsAwarded, bdRaw, ans.TimedOut, ans.AnsweredAt,
			); err != nil {
				return apperr.Internal(err)
			}
		}
	}

	if len(plan.InsertScoreEvents) > 0 {
		for _, ev := range plan.InsertScoreEvents {
			meta := ev.Metadata
			if len(meta) == 0 {
				meta = []byte("{}")
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO score_events (
					id, session_id, session_player_id, team_id, session_question_id,
					points_delta, reason, metadata, created_at
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			`, ev.ID, ev.SessionID, ev.SessionPlayerID, ev.TeamID, ev.SessionQuestionID,
				ev.PointsDelta, ev.Reason, meta, ev.CreatedAt,
			); err != nil {
				return apperr.Internal(err)
			}
		}
	}

	if plan.SaveResult != nil {
		sumRaw, err := json.Marshal(plan.SaveResult.Summary)
		if err != nil {
			return apperr.Internal(err)
		}
		bdRaw, err := json.Marshal(plan.SaveResult.TopicBreakdown)
		if err != nil {
			return apperr.Internal(err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO game_results (id, session_id, summary, topic_breakdown, created_at)
			VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT (session_id) DO UPDATE SET
				summary = EXCLUDED.summary,
				topic_breakdown = EXCLUDED.topic_breakdown
		`, uuid.New(), plan.SaveResult.SessionID, sumRaw, bdRaw, plan.SaveResult.CreatedAt); err != nil {
			return apperr.Internal(err)
		}
	}

	return nil
}

func upsertTeamsTx(ctx context.Context, tx pgQueryer, teams []RoomTeamRecord) error {
	for _, tm := range teams {
		if _, err := tx.Exec(ctx, `
			INSERT INTO teams (
				id, room_id, name, color, order_index, captain_member_id,
				score, streak, remaining_lives, status, created_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
			ON CONFLICT (id) DO UPDATE SET
				name = EXCLUDED.name,
				color = EXCLUDED.color,
				order_index = EXCLUDED.order_index,
				captain_member_id = EXCLUDED.captain_member_id,
				score = EXCLUDED.score,
				streak = EXCLUDED.streak,
				remaining_lives = EXCLUDED.remaining_lives,
				status = EXCLUDED.status
		`, tm.ID, tm.RoomID, tm.Name, tm.Color, tm.OrderIndex, tm.CaptainMemberID,
			tm.Score, tm.Streak, tm.RemainingLives, tm.Status, tm.CreatedAt,
		); err != nil {
			return apperr.Internal(err)
		}
	}
	return nil
}

func upsertMembersTx(ctx context.Context, tx pgQueryer, members []RoomMemberRecord) error {
	for _, m := range members {
		if _, err := tx.Exec(ctx, `
			INSERT INTO room_members (
				id, room_id, user_id, guest_id, display_name, role, status,
				team_id, is_ready, player_token_hash, last_seen_at, joined_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
			ON CONFLICT (id) DO UPDATE SET
				display_name = EXCLUDED.display_name,
				role = EXCLUDED.role,
				status = EXCLUDED.status,
				team_id = EXCLUDED.team_id,
				is_ready = EXCLUDED.is_ready,
				player_token_hash = EXCLUDED.player_token_hash,
				last_seen_at = EXCLUDED.last_seen_at
		`, m.ID, m.RoomID, m.UserID, m.GuestID, m.DisplayName, m.Role, m.Status,
			m.TeamID, m.IsReady, m.PlayerTokenHash, m.LastSeenAt, m.JoinedAt,
		); err != nil {
			return apperr.Internal(err)
		}
	}
	return nil
}
