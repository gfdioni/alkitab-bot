// Package database owns opening SQLite connections for both databases the
// bot uses: the read-only Bible database(s) under BIBLE_DIRECTORY, and the
// writable bot database at BOT_DATABASE. It never contains business logic —
// that belongs in internal/service. It never runs migrations or DDL against
// Bible files.
package database

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"

	_ "modernc.org/sqlite"

	"github.com/gfdioni/alkitab-bot/internal/database/bibledb"
	"github.com/gfdioni/alkitab-bot/internal/database/botdb"
)

// OpenBible opens a Bible SQLite file strictly read-only. mode=ro means
// SQLite refuses any write attempt at the OS/driver level (not just app
// convention); immutable=1 additionally skips file-locking and
// change-detection, which is safe and faster since these files never
// change while the bot runs and are never opened for writing elsewhere.
//
// This is the only place in the codebase allowed to open a Bible file. If
// the file doesn't exist, mode=ro makes SQLite return an error rather than
// creating it — which is what we want; the Bible files must already exist,
// the bot never creates them.
func OpenBible(path string) (*sql.DB, *bibledb.Queries, error) {
	dsn := "file:" + url.PathEscape(path) + "?mode=ro&immutable=1"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("open bible db %s: %w", path, err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, nil, fmt.Errorf("ping bible db %s: %w", path, err)
	}
	return db, bibledb.New(db), nil
}

// OpenBot opens (creating if needed) the writable bot database and applies
// the bot schema (sql/bot_schema.sql, embedded — see schema.go) via
// CREATE TABLE/INDEX IF NOT EXISTS. Safe to call every startup: it never
// drops or alters existing data.
func OpenBot(ctx context.Context, path string) (*sql.DB, *botdb.Queries, error) {
	dsn := "file:" + url.PathEscape(path) + "?mode=rwc&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("open bot db %s: %w", path, err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, nil, fmt.Errorf("ping bot db %s: %w", path, err)
	}
	if _, err := db.ExecContext(ctx, botSchemaSQL); err != nil {
		db.Close()
		return nil, nil, fmt.Errorf("apply bot schema: %w", err)
	}
	// ponytail: no migration framework exists yet; CREATE TABLE IF NOT EXISTS
	// above only helps fresh DBs. For a bot.sqlite created before this column
	// existed, add it here. SQLite has no "ADD COLUMN IF NOT EXISTS", so the
	// error (always "duplicate column name" on every run after the first) is
	// intentionally ignored. Revisit with a real migration tool if more
	// columns like this pile up.
	_, _ = db.ExecContext(ctx, "ALTER TABLE guild_setting ADD COLUMN auto_verse_enabled INTEGER NOT NULL DEFAULT 1")
	return db, botdb.New(db), nil
}
