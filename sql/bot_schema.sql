-- bot.sqlite schema - writable, bot-owned data. Never mix with Bible content.
--
-- book_alias: seeded once at first run from an embedded seed list (see
-- internal/database/seed_aliases.go), then loaded fully into memory by the
-- parser at startup. The parser package itself never hardcodes alias
-- strings - it only knows how to match against whatever aliases the DB
-- (seeded from data, not Go logic) gives it.

CREATE TABLE IF NOT EXISTS book_alias (
    id       INTEGER PRIMARY KEY AUTOINCREMENT,
    book_id  INTEGER NOT NULL,
    alias    TEXT NOT NULL,
    priority INTEGER NOT NULL DEFAULT 0
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_book_alias_alias_nocase
    ON book_alias (alias COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS idx_book_alias_book_id ON book_alias (book_id);

CREATE TABLE IF NOT EXISTS guild_setting (
    guild_id            TEXT PRIMARY KEY,
    default_bible       TEXT NOT NULL DEFAULT 'TB',
    auto_verse_enabled  INTEGER NOT NULL DEFAULT 1,
    updated_at          TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS search_history (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    guild_id   TEXT,
    user_id    TEXT NOT NULL,
    query      TEXT NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_search_history_user ON search_history (user_id, created_at);

CREATE TABLE IF NOT EXISTS usage_stat (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    guild_id   TEXT,
    user_id    TEXT NOT NULL,
    command    TEXT NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_usage_stat_command ON usage_stat (command, created_at);

-- Full-text search index over Bible verse text. Lives here, not in the
-- read-only Bible database, because FTS5 content tables need write access
-- to build. Populated once per Bible version at startup by copying rows
-- from the attached read-only Bible DB (read-only ATTACH, no write back to
-- it) - see internal/database/fts.go. bible_version distinguishes rows
-- when multiple Bible files are loaded (TB, BIS, KJV, ...).
CREATE VIRTUAL TABLE IF NOT EXISTS verse_fts USING fts5(
    bible_version,
    book_id UNINDEXED,
    chapter UNINDEXED,
    verse UNINDEXED,
    text,
    tokenize = 'unicode61'
);

-- FTS index fingerprints. One row per Bible version. Stores a SHA-256
-- checksum of the source Bible .sqlite file so the bot can skip rebuilding
-- the FTS index when the Bible file hasn't changed since last startup.
-- Without this table, the bot rebuilds every FTS index on every restart
-- (~0.5s per version) even though Bible files are immutable.
CREATE TABLE IF NOT EXISTS fts_fingerprint (
    bible_version TEXT PRIMARY KEY,
    fingerprint    TEXT NOT NULL,
    file_path      TEXT NOT NULL,
    indexed_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
