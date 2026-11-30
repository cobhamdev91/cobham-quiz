-- name: GetQuizCategoryByID :one
SELECT * FROM quiz_categories
WHERE id = $1 LIMIT 1;

-- name: GetQuizCategoryBySlug :one
SELECT * FROM quiz_categories
WHERE slug = $1 AND is_active = TRUE LIMIT 1;

-- name: ListQuizzesFiltered :many
SELECT
    q.id,
    q.owner_id,
    q.category_id,
    q.slug,
    q.title,
    q.description,
    q.tags,
    q.visibility,
    q.allow_clone,
    q.default_rules,
    q.status,
    q.created_at,
    q.updated_at,
    c.slug AS category_slug,
    c.name AS category_name,
    COALESCE(u.username, '')::text AS owner_username,
    (SELECT COUNT(*) FROM quiz_topics qt WHERE qt.quiz_id = q.id) AS topic_count,
    (SELECT COUNT(*) FROM questions qs WHERE qs.quiz_id = q.id AND qs.deleted_at IS NULL) AS question_count
FROM quizzes q
JOIN quiz_categories c ON c.id = q.category_id
LEFT JOIN users u ON u.id = q.owner_id
WHERE
    (sqlc.arg(include_all)::bool = TRUE
     OR (q.visibility = 'public' AND q.status = 'published')
     OR (sqlc.narg(viewer_id)::uuid IS NOT NULL AND q.owner_id = sqlc.narg(viewer_id)::uuid))
  AND (sqlc.narg(owner_id)::uuid IS NULL OR q.owner_id = sqlc.narg(owner_id)::uuid)
  AND (sqlc.arg(category_slug)::text = '' OR c.slug = sqlc.arg(category_slug)::text)
  AND (sqlc.arg(tag)::text = '' OR q.tags @> jsonb_build_array(sqlc.arg(tag)::text))
  AND (sqlc.arg(search)::text = ''
       OR q.title ILIKE '%' || sqlc.arg(search)::text || '%'
       OR q.description ILIKE '%' || sqlc.arg(search)::text || '%')
  AND (sqlc.arg(visibility)::text = '' OR q.visibility = sqlc.arg(visibility)::text)
  AND (sqlc.arg(status)::text = '' OR q.status = sqlc.arg(status)::text)
ORDER BY q.updated_at DESC, q.created_at DESC
LIMIT sqlc.arg(limit_rows) OFFSET sqlc.arg(offset_rows);

-- name: CountQuizzesFiltered :one
SELECT COUNT(*)
FROM quizzes q
JOIN quiz_categories c ON c.id = q.category_id
WHERE
    (sqlc.arg(include_all)::bool = TRUE
     OR (q.visibility = 'public' AND q.status = 'published')
     OR (sqlc.narg(viewer_id)::uuid IS NOT NULL AND q.owner_id = sqlc.narg(viewer_id)::uuid))
  AND (sqlc.narg(owner_id)::uuid IS NULL OR q.owner_id = sqlc.narg(owner_id)::uuid)
  AND (sqlc.arg(category_slug)::text = '' OR c.slug = sqlc.arg(category_slug)::text)
  AND (sqlc.arg(tag)::text = '' OR q.tags @> jsonb_build_array(sqlc.arg(tag)::text))
  AND (sqlc.arg(search)::text = ''
       OR q.title ILIKE '%' || sqlc.arg(search)::text || '%'
       OR q.description ILIKE '%' || sqlc.arg(search)::text || '%')
  AND (sqlc.arg(visibility)::text = '' OR q.visibility = sqlc.arg(visibility)::text)
  AND (sqlc.arg(status)::text = '' OR q.status = sqlc.arg(status)::text);

-- name: GetQuizMetaByID :one
SELECT
    q.id,
    q.owner_id,
    q.category_id,
    q.slug,
    q.title,
    q.description,
    q.tags,
    q.visibility,
    q.allow_clone,
    q.default_rules,
    q.status,
    q.created_at,
    q.updated_at,
    c.slug AS category_slug,
    c.name AS category_name,
    COALESCE(u.username, '')::text AS owner_username
FROM quizzes q
JOIN quiz_categories c ON c.id = q.category_id
LEFT JOIN users u ON u.id = q.owner_id
WHERE q.id = $1
LIMIT 1;

-- name: CreateQuiz :one
INSERT INTO quizzes (
    id, owner_id, category_id, slug, title, description, tags, visibility, allow_clone, default_rules, status, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
)
RETURNING *;

-- name: UpdateQuiz :one
UPDATE quizzes
SET category_id = $2,
    title = $3,
    description = $4,
    tags = $5,
    visibility = $6,
    allow_clone = $7,
    default_rules = $8,
    updated_at = $9
WHERE id = $1
RETURNING *;

-- name: SetQuizStatus :one
UPDATE quizzes
SET status = $2,
    updated_at = $3
WHERE id = $1
RETURNING *;

-- name: TouchQuizUpdatedAt :exec
UPDATE quizzes
SET updated_at = $2
WHERE id = $1;

-- name: DeleteQuiz :execrows
DELETE FROM quizzes
WHERE id = $1;

-- name: ListQuizTopics :many
SELECT * FROM quiz_topics
WHERE quiz_id = $1
ORDER BY order_index ASC, created_at ASC;

-- name: GetQuizTopicByID :one
SELECT * FROM quiz_topics
WHERE id = $1 AND quiz_id = $2
LIMIT 1;

-- name: NextTopicOrderIndex :one
SELECT COALESCE(MAX(order_index) + 1, 0)::int
FROM quiz_topics
WHERE quiz_id = $1;

-- name: CreateQuizTopic :one
INSERT INTO quiz_topics (
    id, quiz_id, order_index, title, description, created_at
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING *;

-- name: UpdateQuizTopic :one
UPDATE quiz_topics
SET title = $3,
    description = $4
WHERE id = $1 AND quiz_id = $2
RETURNING *;

-- name: DeleteQuizTopic :execrows
DELETE FROM quiz_topics
WHERE id = $1 AND quiz_id = $2;

-- name: ListActiveQuestionsByQuiz :many
SELECT * FROM questions
WHERE quiz_id = $1 AND deleted_at IS NULL
ORDER BY order_index ASC, created_at ASC;

-- name: GetActiveQuestionByID :one
SELECT * FROM questions
WHERE id = $1 AND quiz_id = $2 AND deleted_at IS NULL
LIMIT 1;

-- name: GetActiveQuestionOnlyByID :one
SELECT * FROM questions
WHERE id = $1 AND deleted_at IS NULL
LIMIT 1;

-- name: CountActiveQuestionsByQuiz :one
SELECT COUNT(*)
FROM questions
WHERE quiz_id = $1 AND deleted_at IS NULL;

-- name: NextQuestionOrderIndex :one
SELECT COALESCE(MAX(order_index) + 1, 0)::int
FROM questions
WHERE quiz_id = $1 AND deleted_at IS NULL;

-- name: CreateQuestion :one
INSERT INTO questions (
    id, quiz_id, topic_id, type, content, answer_schema, settings, explanation, order_index, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
)
RETURNING *;

-- name: UpdateQuestion :one
UPDATE questions
SET topic_id = $3,
    type = $4,
    content = $5,
    answer_schema = $6,
    settings = $7,
    explanation = $8,
    updated_at = $9
WHERE id = $1 AND quiz_id = $2 AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteQuestion :execrows
UPDATE questions
SET deleted_at = $3,
    updated_at = $3
WHERE id = $1 AND quiz_id = $2 AND deleted_at IS NULL;

-- name: UpdateQuestionOrderIndex :execrows
UPDATE questions
SET order_index = $3,
    updated_at = $4
WHERE id = $1 AND quiz_id = $2 AND deleted_at IS NULL;
