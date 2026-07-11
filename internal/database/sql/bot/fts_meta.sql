-- name: GetFTSFingerprint :one
-- Returns the stored SHA-256 fingerprint for one Bible version's FTS index.
-- Returns no rows (sql.ErrNoRows) on first startup or after a version change.
SELECT bible_version, fingerprint, file_path, indexed_at
FROM fts_fingerprint
WHERE bible_version = ?;

-- name: UpsertFTSFingerprint :exec
-- Stores or replaces the fingerprint after an FTS rebuild completes.
-- Primary key on bible_version ensures one fingerprint per version.
INSERT INTO fts_fingerprint (bible_version, fingerprint, file_path, indexed_at)
VALUES (?, ?, ?, CURRENT_TIMESTAMP)
ON CONFLICT (bible_version) DO UPDATE SET
    fingerprint = excluded.fingerprint,
    file_path   = excluded.file_path,
    indexed_at  = excluded.indexed_at;
