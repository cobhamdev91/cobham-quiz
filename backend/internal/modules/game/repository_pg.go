package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

// PostgresRepository implements durable transactional session persistence using pgxpool.Pool.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository creates a PostgresRepository backed by pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

type queryExecutor interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// LoadQuizSource reads quiz header, ordered active questions with topic titles, and user progress flags.
func (r *PostgresRepository) LoadQuizSource(ctx context.Context, quizID uuid.UUID, userID *uuid.UUID) (QuizSource, error) {
	var src QuizSource
	err := r.pool.QueryRow(ctx, `
		SELECT id, owner_id, title, visibility, status
		FROM quizzes
		WHERE id = $1
	`, quizID).Scan(&src.ID, &src.OwnerID, &src.Title, &src.Visibility, &src.Status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return QuizSource{}, apperr.NotFound(map[string]any{"resource": "quiz"})
		}
		return QuizSource{}, apperr.Internal(err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT
			q.id,
			q.topic_id,
			COALESCE(t.title, ''),
			q.type,
			q.content,
			q.answer_schema,
			q.settings,
			q.explanation,
			q.order_index
		FROM questions q
		LEFT JOIN quiz_topics t ON t.id = q.topic_id
		WHERE q.quiz_id = $1 AND q.deleted_at IS NULL
		ORDER BY q.order_index ASC, q.created_at ASC
	`, quizID)
	if err != nil {
		return QuizSource{}, apperr.Internal(err)
	}
	defer rows.Close()

	questions := make([]QuizQuestionSource, 0, 16)
	for rows.Next() {
		var (
			item        QuizQuestionSource
			settingsRaw []byte
		)
		if err := rows.Scan(
			&item.ID,
			&item.TopicID,
			&item.TopicTitle,
			&item.Type,
			&item.Content,
			&item.AnswerSchema,
			&settingsRaw,
			&item.Explanation,
			&item.OrderIndex,
		); err != nil {
			return QuizSource{}, apperr.Internal(err)
		}
		item.Settings = decodeQuestionSettings(settingsRaw)
		questions = append(questions, item)
	}
	if err := rows.Err(); err != nil {
		return QuizSource{}, apperr.Internal(err)
	}
	src.Questions = questions

	if userID != nil {
		pRows, err := r.pool.Query(ctx, `
			SELECT uqp.question_id, uqp.status, uqp.is_flagged
			FROM user_question_progress uqp
			JOIN questions q ON q.id = uqp.question_id AND q.deleted_at IS NULL
			WHERE uqp.user_id = $1 AND q.quiz_id = $2
		`, *userID, quizID)
		if err != nil {
			return QuizSource{}, apperr.Internal(err)
		}
		defer pRows.Close()

		progress := make(map[uuid.UUID]QuestionProgressEntry)
		for pRows.Next() {
			var (
				qID   uuid.UUID
				entry QuestionProgressEntry
			)
			if err := pRows.Scan(&qID, &entry.Status, &entry.IsFlagged); err != nil {
				return QuizSource{}, apperr.Internal(err)
			}
			progress[qID] = entry
		}
		if err := pRows.Err(); err != nil {
			return QuizSource{}, apperr.Internal(err)
		}
		src.Progress = progress
	}

	return src, nil
}

// CreateSession inserts game_sessions, session_players, and batched session_questions inside one transaction.
func (r *PostgresRepository) CreateSession(ctx context.Context, state HotSessionState) error {
	rulesJSON, err := json.Marshal(state.Rules)
	if err != nil {
		return apperr.Internal(fmt.Errorf("marshal rules: %w", err))
	}

	draftsJSON, err := marshalDrafts(state.FreeSheetDrafts)
	if err != nil {
		return apperr.Internal(fmt.Errorf("marshal free_sheet_drafts: %w", err))
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO game_sessions (
			id, quiz_id, quiz_title, host_user_id, mode, rules, status,
			version, current_question_index, total_questions, shuffle_seed,
			started_at, ended_at, question_started_at, question_deadline_at,
			session_deadline_at, paused_remaining_ms, free_sheet_drafts, created_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7,
			$8, $9, $10, $11,
			$12, $13, $14, $15,
			$16, $17, $18, $19
		)
	`,
		state.ID, state.QuizID, state.QuizTitle, state.HostUserID, state.Mode, rulesJSON, state.Status,
		state.Version, state.CurrentQuestionIndex, state.TotalQuestions, state.ShuffleSeed,
		state.StartedAt, state.EndedAt, state.QuestionStartedAt, state.QuestionDeadlineAt,
		state.SessionDeadlineAt, state.PausedRemainingMs, draftsJSON, state.CreatedAt,
	)
	if err != nil {
		return apperr.Internal(err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO session_players (
			id, session_id, user_id, guest_id, display_name, player_token_hash,
			remaining_lives, status, score, streak, best_streak, correct_count, answered_count, total_latency_ms, joined_at
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11, $12, $13, $14, $15
		)
	`,
		state.Player.ID, state.Player.SessionID, state.Player.UserID, state.Player.GuestID,
		state.Player.DisplayName, state.Player.PlayerTokenHash,
		state.Player.RemainingLives, state.Player.Status, state.Player.Score, state.Player.Streak,
		state.Player.BestStreak, state.Player.CorrectCount, state.Player.AnsweredCount,
		state.Player.TotalLatencyMs, state.Player.JoinedAt,
	)
	if err != nil {
		return apperr.Internal(err)
	}

	batch := &pgx.Batch{}
	for _, q := range state.Questions {
		settingsJSON, err := json.Marshal(q.Settings)
		if err != nil {
			return apperr.Internal(err)
		}
		batch.Queue(`
			INSERT INTO session_questions (
				id, session_id, source_question_id, topic_id, topic_title,
				order_index, type, content, answer_schema, settings, explanation
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, $7, $8, $9, $10, $11
			)
		`,
			q.ID, q.SessionID, q.SourceQuestionID, q.TopicID, q.TopicTitle,
			q.OrderIndex, q.Type, []byte(q.PublicContent), []byte(q.AnswerSchema), settingsJSON, q.Explanation,
		)
	}

	br := tx.SendBatch(ctx, batch)
	for range state.Questions {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return apperr.Internal(err)
		}
	}
	if err := br.Close(); err != nil {
		return apperr.Internal(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

// GetSession hydrates complete HotSessionState from PostgreSQL for cold-start or cache-miss fallback.
func (r *PostgresRepository) GetSession(ctx context.Context, sessionID uuid.UUID) (HotSessionState, error) {
	return loadSessionFromExecutor(ctx, r.pool, sessionID, false)
}

// MutateSession executes fn inside an atomic row-locked transaction (SELECT ... FOR UPDATE) and commits changes.
func (r *PostgresRepository) MutateSession(
	ctx context.Context,
	sessionID uuid.UUID,
	fn func(ctx context.Context, state *HotSessionState) (MutationChanges, error),
) (HotSessionState, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return HotSessionState{}, apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	state, err := loadSessionFromExecutor(ctx, tx, sessionID, true)
	if err != nil {
		return HotSessionState{}, err
	}

	changes, err := fn(ctx, &state)
	if err != nil {
		return HotSessionState{}, err
	}

	if changes.StateChanged {
		state.Version++
		draftsJSON, err := marshalDrafts(state.FreeSheetDrafts)
		if err != nil {
			return HotSessionState{}, apperr.Internal(err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE game_sessions
			SET status = $2,
			    version = $3,
			    current_question_index = $4,
			    started_at = $5,
			    ended_at = $6,
			    question_started_at = $7,
			    question_deadline_at = $8,
			    session_deadline_at = $9,
			    paused_remaining_ms = $10,
			    free_sheet_drafts = $11
			WHERE id = $1
		`,
			state.ID, state.Status, state.Version, state.CurrentQuestionIndex,
			state.StartedAt, state.EndedAt, state.QuestionStartedAt,
			state.QuestionDeadlineAt, state.SessionDeadlineAt, state.PausedRemainingMs,
			draftsJSON,
		); err != nil {
			return HotSessionState{}, apperr.Internal(err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE session_players
			SET remaining_lives = $2,
			    status = $3,
			    score = $4,
			    streak = $5,
			    best_streak = $6,
			    correct_count = $7,
			    answered_count = $8,
			    total_latency_ms = $9
			WHERE id = $1
		`,
			state.Player.ID, state.Player.RemainingLives, state.Player.Status, state.Player.Score, state.Player.Streak,
			state.Player.BestStreak, state.Player.CorrectCount, state.Player.AnsweredCount,
			state.Player.TotalLatencyMs,
		); err != nil {
			return HotSessionState{}, apperr.Internal(err)
		}
	}

	pendingAnswers := make([]PlayerAnswerRecord, 0, 1+len(changes.NewAnswers))
	if changes.NewAnswer != nil {
		pendingAnswers = append(pendingAnswers, *changes.NewAnswer)
	}
	if len(changes.NewAnswers) > 0 {
		pendingAnswers = append(pendingAnswers, changes.NewAnswers...)
	}
	if len(pendingAnswers) > 0 {
		if err := persistAnswersAndEvents(ctx, tx, pendingAnswers); err != nil {
			return HotSessionState{}, err
		}
	}

	pendingProgress := make([]ProgressMutation, 0, 1+len(changes.ProgressUpdates))
	if changes.ProgressUserID != nil && changes.ProgressQuestionID != nil && changes.ProgressStatus != "" {
		answeredAt := state.CreatedAt
		if len(pendingAnswers) > 0 {
			answeredAt = pendingAnswers[0].AnsweredAt
		}
		pendingProgress = append(pendingProgress, ProgressMutation{
			UserID:     *changes.ProgressUserID,
			QuestionID: *changes.ProgressQuestionID,
			Status:     changes.ProgressStatus,
			AnsweredAt: answeredAt,
		})
	}
	if len(changes.ProgressUpdates) > 0 {
		pendingProgress = append(pendingProgress, changes.ProgressUpdates...)
	}
	if len(pendingProgress) > 0 {
		if err := persistProgressBatch(ctx, tx, pendingProgress); err != nil {
			return HotSessionState{}, err
		}
	}

	if changes.ResultSummary != nil {
		sumJSON, err := json.Marshal(changes.ResultSummary)
		if err != nil {
			return HotSessionState{}, apperr.Internal(err)
		}
		topicJSON, err := json.Marshal(changes.TopicBreakdown)
		if err != nil {
			return HotSessionState{}, apperr.Internal(err)
		}
		createdAt := state.CreatedAt
		if changes.EndedAt != nil {
			createdAt = *changes.EndedAt
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO game_results (id, session_id, summary, topic_breakdown, created_at)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (session_id) DO NOTHING
		`, uuid.New(), state.ID, sumJSON, topicJSON, createdAt); err != nil {
			return HotSessionState{}, apperr.Internal(err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return HotSessionState{}, apperr.Internal(err)
	}
	return state, nil
}

// GetResult retrieves finalized summary and topic breakdown for sessionID.
func (r *PostgresRepository) GetResult(ctx context.Context, sessionID uuid.UUID) (PersistedResult, error) {
	var (
		sumRaw   []byte
		topicRaw []byte
		res      PersistedResult
	)
	err := r.pool.QueryRow(ctx, `
		SELECT summary, topic_breakdown
		FROM game_results
		WHERE session_id = $1
	`, sessionID).Scan(&sumRaw, &topicRaw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PersistedResult{}, apperr.NotFound(map[string]any{"resource": "game_result"})
		}
		return PersistedResult{}, apperr.Internal(err)
	}
	if err := json.Unmarshal(sumRaw, &res.Summary); err != nil {
		return PersistedResult{}, apperr.Internal(err)
	}
	if err := json.Unmarshal(topicRaw, &res.TopicBreakdown); err != nil {
		return PersistedResult{}, apperr.Internal(err)
	}
	return res, nil
}

// ListHistory queries paginated historical solo sessions belonging to userID.
func (r *PostgresRepository) ListHistory(ctx context.Context, userID uuid.UUID, filter GameHistoryFilter) (GameHistoryResult, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}
	mode := strings.TrimSpace(filter.Mode)
	status := strings.TrimSpace(filter.Status)

	var total int64
	if err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM game_sessions gs
		WHERE gs.host_user_id = $1
		  AND gs.room_id IS NULL
		  AND ($2 = '' OR gs.mode = $2)
		  AND ($3 = '' OR gs.status = $3)
	`, userID, mode, status).Scan(&total); err != nil {
		return GameHistoryResult{}, apperr.Internal(err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT
			gs.id,
			gs.quiz_id,
			gs.quiz_title,
			gs.mode,
			gs.status,
			sp.score,
			sp.correct_count,
			sp.answered_count,
			gs.total_questions,
			gs.started_at,
			gs.ended_at,
			gs.created_at,
			gr.summary
		FROM game_sessions gs
		JOIN session_players sp ON sp.session_id = gs.id AND sp.user_id = $1
		LEFT JOIN game_results gr ON gr.session_id = gs.id
		WHERE gs.host_user_id = $1
		  AND gs.room_id IS NULL
		  AND ($2 = '' OR gs.mode = $2)
		  AND ($3 = '' OR gs.status = $3)
		ORDER BY gs.created_at DESC
		LIMIT $4 OFFSET $5
	`, userID, mode, status, limit, offset)
	if err != nil {
		return GameHistoryResult{}, apperr.Internal(err)
	}
	defer rows.Close()

	items := make([]GameHistoryItem, 0, limit)
	for rows.Next() {
		var (
			item       GameHistoryItem
			summaryRaw []byte
		)
		if err := rows.Scan(
			&item.SessionID,
			&item.QuizID,
			&item.QuizTitle,
			&item.Mode,
			&item.Status,
			&item.Score,
			&item.CorrectCount,
			&item.AnsweredCount,
			&item.TotalQuestions,
			&item.StartedAt,
			&item.EndedAt,
			&item.CreatedAt,
			&summaryRaw,
		); err != nil {
			return GameHistoryResult{}, apperr.Internal(err)
		}
		if len(summaryRaw) > 0 {
			var sum GameResultSummary
			if json.Unmarshal(summaryRaw, &sum) == nil {
				item.AccuracyPercent = sum.AccuracyPercent
				item.Rank = sum.Rank
			}
		} else if item.AnsweredCount > 0 {
			item.AccuracyPercent = roundAccuracy(float64(item.CorrectCount), item.AnsweredCount)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return GameHistoryResult{}, apperr.Internal(err)
	}
	return GameHistoryResult{Items: items, Total: total}, nil
}

// SetQuestionFlag toggles is_flagged on user_question_progress for an existing active question using unseen default status.
func (r *PostgresRepository) SetQuestionFlag(ctx context.Context, userID, questionID uuid.UUID, flagged bool, now time.Time) (bool, error) {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO user_question_progress (id, user_id, question_id, status, is_flagged, last_answered_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id, question_id)
		DO UPDATE SET is_flagged = EXCLUDED.is_flagged
	`, uuid.New(), userID, questionID, ProgressStatusUnseen, flagged, now)
	if err != nil {
		return false, apperr.Internal(err)
	}
	return flagged, nil
}

// LoadQuestionPlayableInfo returns parent quiz ownership and publication metadata for an active question.
func (r *PostgresRepository) LoadQuestionPlayableInfo(ctx context.Context, questionID uuid.UUID) (QuizSource, error) {
	var src QuizSource
	err := r.pool.QueryRow(ctx, `
		SELECT qz.id, qz.owner_id, qz.title, qz.visibility, qz.status
		FROM questions q
		JOIN quizzes qz ON qz.id = q.quiz_id
		WHERE q.id = $1 AND q.deleted_at IS NULL
	`, questionID).Scan(&src.ID, &src.OwnerID, &src.Title, &src.Visibility, &src.Status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return QuizSource{}, apperr.NotFound(map[string]any{"resource": "question"})
		}
		return QuizSource{}, apperr.Internal(err)
	}
	return src, nil
}

// GetUserQuestionFlags loads all bookmarked source question IDs for userID.
func (r *PostgresRepository) GetUserQuestionFlags(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]bool, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT question_id
		FROM user_question_progress
		WHERE user_id = $1 AND is_flagged = TRUE
	`, userID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer rows.Close()

	flags := make(map[uuid.UUID]bool)
	for rows.Next() {
		var qID uuid.UUID
		if err := rows.Scan(&qID); err != nil {
			return nil, apperr.Internal(err)
		}
		flags[qID] = true
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal(err)
	}
	return flags, nil
}

// GetQuizProgressSummary aggregates wrong, flagged, wrong-or-flagged union, and mastered question counts for userID on quizID.
func (r *PostgresRepository) GetQuizProgressSummary(ctx context.Context, userID, quizID uuid.UUID) (QuizProgressSummary, error) {
	summary := QuizProgressSummary{QuizID: quizID}
	err := r.pool.QueryRow(ctx, `
		SELECT
			COALESCE(COUNT(*) FILTER (WHERE uqp.status = 'wrong'), 0)::int,
			COALESCE(COUNT(*) FILTER (WHERE uqp.is_flagged = TRUE), 0)::int,
			COALESCE(COUNT(*) FILTER (WHERE uqp.status = 'wrong' OR uqp.is_flagged = TRUE), 0)::int,
			COALESCE(COUNT(*) FILTER (WHERE uqp.status = 'mastered'), 0)::int
		FROM user_question_progress uqp
		JOIN questions q ON q.id = uqp.question_id AND q.deleted_at IS NULL
		WHERE uqp.user_id = $1 AND q.quiz_id = $2
	`, userID, quizID).Scan(&summary.WrongCount, &summary.FlaggedCount, &summary.WrongOrFlaggedCount, &summary.MasteredCount)
	if err != nil {
		return QuizProgressSummary{}, apperr.Internal(err)
	}
	return summary, nil
}

func loadSessionFromExecutor(ctx context.Context, q queryExecutor, sessionID uuid.UUID, forUpdate bool) (HotSessionState, error) {
	var (
		state     HotSessionState
		rulesRaw  []byte
		draftsRaw []byte
	)
	lockClause := ""
	if forUpdate {
		lockClause = " FOR UPDATE"
	}

	err := q.QueryRow(ctx, `
		SELECT
			id, quiz_id, quiz_title, host_user_id, mode, rules, status,
			version, current_question_index, total_questions, shuffle_seed,
			started_at, ended_at, question_started_at, question_deadline_at,
			session_deadline_at, paused_remaining_ms, free_sheet_drafts, created_at
		FROM game_sessions
		WHERE id = $1`+lockClause, sessionID).Scan(
		&state.ID, &state.QuizID, &state.QuizTitle, &state.HostUserID, &state.Mode, &rulesRaw, &state.Status,
		&state.Version, &state.CurrentQuestionIndex, &state.TotalQuestions, &state.ShuffleSeed,
		&state.StartedAt, &state.EndedAt, &state.QuestionStartedAt, &state.QuestionDeadlineAt,
		&state.SessionDeadlineAt, &state.PausedRemainingMs, &draftsRaw, &state.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return HotSessionState{}, apperr.NotFound(map[string]any{"resource": "session"})
		}
		return HotSessionState{}, apperr.Internal(err)
	}
	if len(rulesRaw) > 0 {
		if err := json.Unmarshal(rulesRaw, &state.Rules); err != nil {
			return HotSessionState{}, apperr.Internal(err)
		}
	}
	if len(draftsRaw) > 0 {
		if drafts, err := unmarshalDrafts(draftsRaw); err == nil && len(drafts) > 0 {
			state.FreeSheetDrafts = drafts
		}
	}

	err = q.QueryRow(ctx, `
		SELECT
			id, session_id, user_id, guest_id, display_name, player_token_hash,
			remaining_lives, status, score, streak, best_streak, correct_count, answered_count, total_latency_ms, joined_at
		FROM session_players
		WHERE session_id = $1
		ORDER BY joined_at ASC
		LIMIT 1
	`, sessionID).Scan(
		&state.Player.ID, &state.Player.SessionID, &state.Player.UserID, &state.Player.GuestID,
		&state.Player.DisplayName, &state.Player.PlayerTokenHash, &state.Player.RemainingLives, &state.Player.Status,
		&state.Player.Score, &state.Player.Streak, &state.Player.BestStreak,
		&state.Player.CorrectCount, &state.Player.AnsweredCount, &state.Player.TotalLatencyMs,
		&state.Player.JoinedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return HotSessionState{}, apperr.NotFound(map[string]any{"resource": "session_player"})
		}
		return HotSessionState{}, apperr.Internal(err)
	}

	qRows, err := q.Query(ctx, `
		SELECT
			id, session_id, source_question_id, topic_id, topic_title,
			order_index, type, content, answer_schema, settings, explanation
		FROM session_questions
		WHERE session_id = $1
		ORDER BY order_index ASC
	`, sessionID)
	if err != nil {
		return HotSessionState{}, apperr.Internal(err)
	}
	defer qRows.Close()

	state.Questions = make([]SessionQuestionSnapshot, 0, state.TotalQuestions)
	for qRows.Next() {
		var (
			sq          SessionQuestionSnapshot
			settingsRaw []byte
		)
		if err := qRows.Scan(
			&sq.ID, &sq.SessionID, &sq.SourceQuestionID, &sq.TopicID, &sq.TopicTitle,
			&sq.OrderIndex, &sq.Type, &sq.PublicContent, &sq.AnswerSchema, &settingsRaw, &sq.Explanation,
		); err != nil {
			return HotSessionState{}, apperr.Internal(err)
		}
		sq.Settings = decodeQuestionSettings(settingsRaw)
		state.Questions = append(state.Questions, sq)
	}
	if err := qRows.Err(); err != nil {
		return HotSessionState{}, apperr.Internal(err)
	}

	aRows, err := q.Query(ctx, `
		SELECT
			id, session_id, session_question_id, session_player_id,
			idempotency_key, submission, is_correct, correctness_ratio,
			latency_ms, points_awarded, score_breakdown, timed_out, skipped, answered_at
		FROM player_answers
		WHERE session_id = $1
		ORDER BY answered_at ASC
	`, sessionID)
	if err != nil {
		return HotSessionState{}, apperr.Internal(err)
	}
	defer aRows.Close()

	state.Answers = make([]PlayerAnswerRecord, 0, state.TotalQuestions)
	for aRows.Next() {
		var (
			ans          PlayerAnswerRecord
			breakdownRaw []byte
		)
		if err := aRows.Scan(
			&ans.ID, &ans.SessionID, &ans.SessionQuestionID, &ans.SessionPlayerID,
			&ans.IdempotencyKey, &ans.Submission, &ans.IsCorrect, &ans.CorrectnessRatio,
			&ans.LatencyMs, &ans.PointsAwarded, &breakdownRaw, &ans.TimedOut, &ans.Skipped, &ans.AnsweredAt,
		); err != nil {
			return HotSessionState{}, apperr.Internal(err)
		}
		if len(breakdownRaw) > 0 {
			_ = json.Unmarshal(breakdownRaw, &ans.ScoreBreakdown)
		}
		state.Answers = append(state.Answers, ans)
	}
	if err := aRows.Err(); err != nil {
		return HotSessionState{}, apperr.Internal(err)
	}

	return state, nil
}

func decodeQuestionSettings(raw []byte) contracts.QuestionSettings {
	var settings contracts.QuestionSettings
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &settings)
	}
	return settings
}

func marshalDrafts(drafts map[string]json.RawMessage) ([]byte, error) {
	if len(drafts) == 0 {
		return []byte("{}"), nil
	}
	return json.Marshal(drafts)
}

func unmarshalDrafts(raw []byte) (map[string]json.RawMessage, error) {
	var out map[string]json.RawMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func persistAnswersAndEvents(ctx context.Context, tx pgx.Tx, answers []PlayerAnswerRecord) error {
	ansBatch := &pgx.Batch{}
	evBatch := &pgx.Batch{}
	evCount := 0

	for _, ans := range answers {
		breakdownJSON, err := json.Marshal(ans.ScoreBreakdown)
		if err != nil {
			return apperr.Internal(err)
		}
		ansBatch.Queue(`
			INSERT INTO player_answers (
				id, session_id, session_question_id, session_player_id,
				idempotency_key, submission, is_correct, correctness_ratio,
				latency_ms, points_awarded, score_breakdown, timed_out, skipped, answered_at
			) VALUES (
				$1, $2, $3, $4,
				$5, $6, $7, $8,
				$9, $10, $11, $12, $13, $14
			)
			ON CONFLICT DO NOTHING
		`,
			ans.ID, ans.SessionID, ans.SessionQuestionID, ans.SessionPlayerID,
			ans.IdempotencyKey, []byte(ans.Submission), ans.IsCorrect, ans.CorrectnessRatio,
			ans.LatencyMs, ans.PointsAwarded, breakdownJSON, ans.TimedOut, ans.Skipped, ans.AnsweredAt,
		)

		for _, item := range ans.ScoreBreakdown {
			metaJSON, err := json.Marshal(map[string]any{"component": item.Component})
			if err != nil {
				return apperr.Internal(err)
			}
			evBatch.Queue(`
				INSERT INTO score_events (
					id, session_id, session_player_id, session_question_id,
					points_delta, reason, metadata, created_at
				) VALUES (
					$1, $2, $3, $4,
					$5, $6, $7, $8
				)
			`,
				uuid.New(), ans.SessionID, ans.SessionPlayerID, ans.SessionQuestionID,
				item.Delta, item.Component, metaJSON, ans.AnsweredAt,
			)
			evCount++
		}
	}

	ar := tx.SendBatch(ctx, ansBatch)
	for range answers {
		if _, err := ar.Exec(); err != nil {
			_ = ar.Close()
			return apperr.Internal(err)
		}
	}
	if err := ar.Close(); err != nil {
		return apperr.Internal(err)
	}

	if evCount > 0 {
		er := tx.SendBatch(ctx, evBatch)
		for i := 0; i < evCount; i++ {
			if _, err := er.Exec(); err != nil {
				_ = er.Close()
				return apperr.Internal(err)
			}
		}
		if err := er.Close(); err != nil {
			return apperr.Internal(err)
		}
	}
	return nil
}

func persistProgressBatch(ctx context.Context, tx pgx.Tx, items []ProgressMutation) error {
	batch := &pgx.Batch{}
	for _, p := range items {
		batch.Queue(`
			INSERT INTO user_question_progress (id, user_id, question_id, status, is_flagged, last_answered_at)
			VALUES ($1, $2, $3, $4, FALSE, $5)
			ON CONFLICT (user_id, question_id)
			DO UPDATE SET status = EXCLUDED.status, last_answered_at = EXCLUDED.last_answered_at
		`, uuid.New(), p.UserID, p.QuestionID, p.Status, p.AnsweredAt)
	}
	br := tx.SendBatch(ctx, batch)
	for range items {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return apperr.Internal(err)
		}
	}
	if err := br.Close(); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

