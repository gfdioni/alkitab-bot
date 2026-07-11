-- name: InsertFTSVerse :exec
-- Used once at startup per Bible version to populate verse_fts by reading
-- from the attached read-only Bible DB. Never called per-request.
INSERT INTO verse_fts (bible_version, book_id, chapter, verse, text)
VALUES (?, ?, ?, ?, ?);

-- name: CountFTSVersesForVersion :one
SELECT COUNT(*) FROM verse_fts WHERE bible_version = ?;

-- name: DeleteFTSVersion :exec
-- Lets startup rebuild an index (e.g. after a Bible file changes) without
-- leaving stale duplicate rows.
DELETE FROM verse_fts WHERE bible_version = ?;
