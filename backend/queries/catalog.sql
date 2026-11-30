-- name: ListActiveCategories :many
SELECT * FROM quiz_categories
WHERE is_active = TRUE
ORDER BY order_index ASC, name ASC;

-- name: GetSystemSetting :one
SELECT * FROM system_settings
WHERE key = $1 LIMIT 1;

-- name: ListPublicQuizzesSummary :many
SELECT
    q.id,
    q.slug,
    q.title,
    q.description,
    q.tags,
    q.visibility,
    q.status,
    c.slug AS category_slug,
    c.name AS category_name,
    (SELECT COUNT(*) FROM quiz_topics qt WHERE qt.quiz_id = q.id) AS topic_count,
    (SELECT COUNT(*) FROM questions qs WHERE qs.quiz_id = q.id AND qs.deleted_at IS NULL) AS question_count
FROM quizzes q
JOIN quiz_categories c ON c.id = q.category_id
WHERE q.visibility = 'public' AND q.status = 'published'
ORDER BY q.created_at DESC;

