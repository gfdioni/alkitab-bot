-- name: GetMetadata :one
SELECT key, value FROM metadata WHERE key = ?;

-- name: ListMetadata :many
SELECT key, value FROM metadata;
