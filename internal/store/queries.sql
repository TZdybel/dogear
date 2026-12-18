-- name: CreateImport :one
INSERT INTO imports (source_url, created_at)
VALUES (?, ?)
ON CONFLICT (source_url) DO NOTHING
RETURNING id;

-- name: GetImportByURL :one
SELECT id, source_url, status, created_at
FROM imports
WHERE source_url = ?;

-- name: ListImports :many
SELECT id, source_url, status, created_at
FROM imports
ORDER BY id DESC
LIMIT ?;
