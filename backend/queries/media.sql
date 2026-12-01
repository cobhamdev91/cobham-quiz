-- name: CreateMediaAsset :one
INSERT INTO media_assets (id, uploader_id, bucket, object_key, content_type, size_bytes)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, uploader_id, bucket, object_key, content_type, size_bytes, created_at;

-- name: GetMediaAssetByID :one
SELECT id, uploader_id, bucket, object_key, content_type, size_bytes, created_at
FROM media_assets
WHERE id = $1;
