package quiz

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

type pgRepository struct {
	pool *pgxpool.Pool
	tx   pgx.Tx
	*sqlcgen.Queries
}

// NewPostgresRepository adapts *pgxpool.Pool and *sqlcgen.Queries into a quiz Repository and contracts.QuizSourceReader.
func NewPostgresRepository(pool *pgxpool.Pool, q *sqlcgen.Queries) Repository {
	return &pgRepository{pool: pool, Queries: q}
}

// NewQuizSourceReader constructs a contracts.QuizSourceReader backed by PostgreSQL for decoupled gameplay modules.
func NewQuizSourceReader(pool *pgxpool.Pool, q *sqlcgen.Queries) contracts.QuizSourceReader {
	return NewPostgresRepository(pool, q)
}

func (r *pgRepository) WithTx(ctx context.Context, fn func(Repository) error) error {
	if r.pool == nil {
		return fn(r)
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	txRepo := &pgRepository{
		pool:    nil,
		tx:      tx,
		Queries: r.Queries.WithTx(tx),
	}
	if err := fn(txRepo); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

func (r *pgRepository) CreateQuizWithUniqueSlug(ctx context.Context, params sqlcgen.CreateQuizParams) (sqlcgen.Quiz, error) {
	base := strings.TrimRight(slugify(params.Slug), "-")
	if base == "" {
		base = "quiz"
	}
	for attempt := 0; attempt < 6; attempt++ {
		if attempt > 0 {
			params.Slug = fmt.Sprintf("%s-%s", base, randomHexShort())
		}
		if r.tx == nil {
			row, err := r.Queries.CreateQuiz(ctx, params)
			if err == nil {
				return row, nil
			}
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				continue
			}
			return sqlcgen.Quiz{}, apperr.Internal(err)
		}

		// Use a savepoint so a 23505 slug collision never aborts the caller transaction.
		sp, err := r.tx.Begin(ctx)
		if err != nil {
			return sqlcgen.Quiz{}, apperr.Internal(err)
		}
		row, err := r.Queries.WithTx(sp).CreateQuiz(ctx, params)
		if err == nil {
			if commitErr := sp.Commit(ctx); commitErr != nil {
				return sqlcgen.Quiz{}, apperr.Internal(commitErr)
			}
			return row, nil
		}
		_ = sp.Rollback(ctx)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			continue
		}
		return sqlcgen.Quiz{}, apperr.Internal(err)
	}
	return sqlcgen.Quiz{}, apperr.Conflict("", map[string]any{"field": "slug", "reason": "collision"})
}

// LoadQuizSource reads quiz header, ordered active questions with topic titles, and optional learner progress.
func (r *pgRepository) LoadQuizSource(ctx context.Context, quizID uuid.UUID, viewerUserID *uuid.UUID) (contracts.QuizSource, error) {
	if r.pool == nil {
		return contracts.QuizSource{}, apperr.Internal(errors.New("postgres pool not configured"))
	}

	var src contracts.QuizSource
	err := r.pool.QueryRow(ctx, `
		SELECT id, owner_id, title, visibility, status
		FROM quizzes
		WHERE id = $1
	`, quizID).Scan(&src.ID, &src.OwnerID, &src.Title, &src.Visibility, &src.Status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return contracts.QuizSource{}, apperr.NotFound(map[string]any{"resource": "quiz"})
		}
		return contracts.QuizSource{}, apperr.Internal(err)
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
		return contracts.QuizSource{}, apperr.Internal(err)
	}
	defer rows.Close()

	questions := make([]contracts.QuizQuestionSource, 0, 16)
	for rows.Next() {
		var (
			item        contracts.QuizQuestionSource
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
			return contracts.QuizSource{}, apperr.Internal(err)
		}
		item.Settings = decodeQuestionSettings(settingsRaw)
		questions = append(questions, item)
	}
	if err := rows.Err(); err != nil {
		return contracts.QuizSource{}, apperr.Internal(err)
	}
	src.Questions = questions

	if viewerUserID != nil {
		pRows, err := r.pool.Query(ctx, `
			SELECT uqp.question_id, uqp.status, uqp.is_flagged
			FROM user_question_progress uqp
			JOIN questions q ON q.id = uqp.question_id AND q.deleted_at IS NULL
			WHERE uqp.user_id = $1 AND q.quiz_id = $2
		`, *viewerUserID, quizID)
		if err != nil {
			return contracts.QuizSource{}, apperr.Internal(err)
		}
		defer pRows.Close()

		progress := make(map[uuid.UUID]contracts.QuestionProgressEntry)
		for pRows.Next() {
			var (
				qID   uuid.UUID
				entry contracts.QuestionProgressEntry
			)
			if err := pRows.Scan(&qID, &entry.Status, &entry.IsFlagged); err != nil {
				return contracts.QuizSource{}, apperr.Internal(err)
			}
			progress[qID] = entry
		}
		if err := pRows.Err(); err != nil {
			return contracts.QuizSource{}, apperr.Internal(err)
		}
		src.Progress = progress
	}

	return src, nil
}
