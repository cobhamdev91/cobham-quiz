-- name: UpsertQuizCategory :one
INSERT INTO quiz_categories (
    id, slug, name, description, order_index, is_active, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
ON CONFLICT (slug) DO UPDATE SET
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    order_index = EXCLUDED.order_index,
    is_active = EXCLUDED.is_active,
    updated_at = EXCLUDED.updated_at
RETURNING *;

-- name: UpsertQuiz :one
INSERT INTO quizzes (
    id, owner_id, category_id, slug, title, description, tags, visibility, allow_clone, default_rules, status, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
)
ON CONFLICT (slug) DO UPDATE SET
    category_id = EXCLUDED.category_id,
    title = EXCLUDED.title,
    description = EXCLUDED.description,
    tags = EXCLUDED.tags,
    visibility = EXCLUDED.visibility,
    allow_clone = EXCLUDED.allow_clone,
    default_rules = EXCLUDED.default_rules,
    status = EXCLUDED.status,
    updated_at = EXCLUDED.updated_at
RETURNING *;

-- name: UpsertQuizTopic :one
INSERT INTO quiz_topics (
    id, quiz_id, order_index, title, description, created_at
) VALUES (
    $1, $2, $3, $4, $5, $6
)
ON CONFLICT (quiz_id, order_index) DO UPDATE SET
    title = EXCLUDED.title,
    description = EXCLUDED.description
RETURNING *;

-- name: UpsertQuestion :one
INSERT INTO questions (
    id, quiz_id, topic_id, type, content, answer_schema, settings, explanation, order_index, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
)
ON CONFLICT (id) DO UPDATE SET
    quiz_id = EXCLUDED.quiz_id,
    topic_id = EXCLUDED.topic_id,
    type = EXCLUDED.type,
    content = EXCLUDED.content,
    answer_schema = EXCLUDED.answer_schema,
    settings = EXCLUDED.settings,
    explanation = EXCLUDED.explanation,
    order_index = EXCLUDED.order_index,
    updated_at = EXCLUDED.updated_at,
    deleted_at = NULL
RETURNING *;

-- name: InsertDefaultSystemSettingIfAbsent :exec
INSERT INTO system_settings (key, value, updated_at)
VALUES ($1, $2, $3)
ON CONFLICT (key) DO NOTHING;

-- name: CountCategories :one
SELECT COUNT(*) FROM quiz_categories;

-- name: CountTopicsByQuiz :one
SELECT COUNT(*) FROM quiz_topics WHERE quiz_id = $1;

-- name: CountQuestionsByQuiz :one
SELECT COUNT(*) FROM questions WHERE quiz_id = $1 AND deleted_at IS NULL;

