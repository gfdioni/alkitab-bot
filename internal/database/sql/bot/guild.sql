-- name: GetGuildSetting :one
SELECT guild_id, default_bible, auto_verse_enabled, updated_at FROM guild_setting WHERE guild_id = ?;

-- name: UpsertGuildSetting :exec
INSERT INTO guild_setting (guild_id, default_bible, updated_at)
VALUES (?, ?, CURRENT_TIMESTAMP)
ON CONFLICT (guild_id) DO UPDATE SET
    default_bible = excluded.default_bible,
    updated_at = excluded.updated_at;

-- name: UpsertGuildAutoVerse :exec
INSERT INTO guild_setting (guild_id, auto_verse_enabled, updated_at)
VALUES (?, ?, CURRENT_TIMESTAMP)
ON CONFLICT (guild_id) DO UPDATE SET
    auto_verse_enabled = excluded.auto_verse_enabled,
    updated_at = excluded.updated_at;

-- name: InsertSearchHistory :exec
INSERT INTO search_history (guild_id, user_id, query) VALUES (?, ?, ?);

-- name: InsertUsageStat :exec
INSERT INTO usage_stat (guild_id, user_id, command) VALUES (?, ?, ?);

-- name: ListBookAliases :many
-- Loaded once into memory at startup by the parser; not queried per-request.
SELECT id, book_id, alias, priority FROM book_alias ORDER BY priority DESC, alias;

-- name: InsertBookAlias :exec
INSERT INTO book_alias (book_id, alias, priority) VALUES (?, ?, ?)
ON CONFLICT (alias) DO NOTHING;

-- name: CountBookAliases :one
SELECT COUNT(*) FROM book_alias;
