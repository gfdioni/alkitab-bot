package repository

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/gfdioni/alkitab-bot/internal/database/botdb"
)

func newBotTestDB(t *testing.T) (*sql.DB, *botdb.Queries) {
	t.Helper()

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open in-memory sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	schema := `
	CREATE TABLE IF NOT EXISTS book_alias (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		book_id INTEGER NOT NULL,
		alias TEXT NOT NULL,
		priority INTEGER NOT NULL DEFAULT 0
	);
	CREATE UNIQUE INDEX IF NOT EXISTS idx_book_alias_alias_nocase
		ON book_alias (alias COLLATE NOCASE);
	CREATE TABLE IF NOT EXISTS guild_setting (
		guild_id TEXT PRIMARY KEY,
		default_bible TEXT NOT NULL DEFAULT 'TB',
		auto_verse_enabled INTEGER NOT NULL DEFAULT 1,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS search_history (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		guild_id TEXT,
		user_id TEXT NOT NULL,
		query TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS usage_stat (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		guild_id TEXT,
		user_id TEXT NOT NULL,
		command TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE VIRTUAL TABLE IF NOT EXISTS verse_fts USING fts5(
		bible_version,
		book_id UNINDEXED,
		chapter UNINDEXED,
		verse UNINDEXED,
		text,
		tokenize = 'unicode61'
	);
	CREATE TABLE IF NOT EXISTS fts_fingerprint (
		bible_version TEXT PRIMARY KEY,
		fingerprint    TEXT NOT NULL,
		file_path      TEXT NOT NULL,
		indexed_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	`
	if _, err := db.ExecContext(context.Background(), schema); err != nil {
		t.Fatalf("create bot schema: %v", err)
	}

	return db, botdb.New(db)
}

func TestBotRepository_ListBookAliases(t *testing.T) {
	db, q := newBotTestDB(t)
	repo := NewBotRepository(db, q)

	for _, a := range []struct {
		bookID   int64
		alias    string
		priority int64
	}{
		{1, "Kej", 100},
		{1, "Kejadian", 50},
		{2, "Kel", 100},
	} {
		if err := q.InsertBookAlias(context.Background(), botdb.InsertBookAliasParams{
			BookID:   a.bookID,
			Alias:    a.alias,
			Priority: a.priority,
		}); err != nil {
			t.Fatalf("insert alias %s: %v", a.alias, err)
		}
	}
	_ = db

	aliases, err := repo.ListBookAliases(context.Background())
	if err != nil {
		t.Fatalf("ListBookAliases: %v", err)
	}
	if len(aliases) != 3 {
		t.Fatalf("expected 3 aliases, got %d", len(aliases))
	}
}

func TestBotRepository_ListBookAliases_Empty(t *testing.T) {
	db, q := newBotTestDB(t)
	repo := NewBotRepository(db, q)

	aliases, err := repo.ListBookAliases(context.Background())
	if err != nil {
		t.Fatalf("ListBookAliases: %v", err)
	}
	if len(aliases) != 0 {
		t.Errorf("expected 0 aliases, got %d", len(aliases))
	}
}

func TestBotRepository_GetGuildDefaultBible(t *testing.T) {
	db, q := newBotTestDB(t)
	repo := NewBotRepository(db, q)

	if err := q.UpsertGuildSetting(context.Background(), botdb.UpsertGuildSettingParams{
		GuildID:      "guild-1",
		DefaultBible: "BIS",
	}); err != nil {
		t.Fatalf("upsert guild setting: %v", err)
	}
	_ = db

	bible, err := repo.GetGuildDefaultBible(context.Background(), "guild-1")
	if err != nil {
		t.Fatalf("GetGuildDefaultBible: %v", err)
	}
	if bible != "BIS" {
		t.Errorf("expected BIS, got %s", bible)
	}
}

func TestBotRepository_GetGuildDefaultBible_NotFound(t *testing.T) {
	db, q := newBotTestDB(t)
	repo := NewBotRepository(db, q)

	_, err := repo.GetGuildDefaultBible(context.Background(), "nonexistent")
	if err == nil {
		t.Fatal("expected error for non-existent guild")
	}
}

func TestBotRepository_SetGuildDefaultBible(t *testing.T) {
	db, q := newBotTestDB(t)
	repo := NewBotRepository(db, q)

	if err := repo.SetGuildDefaultBible(context.Background(), "guild-2", "TB"); err != nil {
		t.Fatalf("SetGuildDefaultBible: %v", err)
	}
	_ = db

	gs, err := q.GetGuildSetting(context.Background(), "guild-2")
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if gs.DefaultBible != "TB" {
		t.Errorf("expected TB, got %s", gs.DefaultBible)
	}
}

func TestBotRepository_RecordSearchHistory(t *testing.T) {
	db, q := newBotTestDB(t)
	repo := NewBotRepository(db, q)

	if err := repo.RecordSearchHistory(context.Background(), "guild-1", "user-1", "Yohanes 3:16"); err != nil {
		t.Fatalf("RecordSearchHistory: %v", err)
	}
}

func TestBotRepository_RecordUsageStat(t *testing.T) {
	db, q := newBotTestDB(t)
	repo := NewBotRepository(db, q)

	if err := repo.RecordUsageStat(context.Background(), "guild-1", "user-1", "verse"); err != nil {
		t.Fatalf("RecordUsageStat: %v", err)
	}
}

func TestBotRepository_SearchVerses(t *testing.T) {
	db, q := newBotTestDB(t)
	repo := NewBotRepository(db, q)

	for _, v := range []struct {
		bibleVersion, bookID, chapter, verse, text string
	}{
		{"TB", "1", "1", "1", "Pada mulanya Allah menciptakan langit dan bumi."},
		{"TB", "1", "1", "2", "Bumi belum berbentuk dan kosong."},
		{"BIS", "1", "1", "1", "Pada mulanya Allah menciptakan langit dan bumi."},
	} {
		if _, err := db.ExecContext(context.Background(),
			"INSERT INTO verse_fts (bible_version, book_id, chapter, verse, text) VALUES (?, ?, ?, ?, ?)",
			v.bibleVersion, v.bookID, v.chapter, v.verse, v.text); err != nil {
			t.Fatalf("insert fts verse: %v", err)
		}
	}

	results, err := repo.SearchVerses(context.Background(), "TB", "Allah", 10)
	if err != nil {
		t.Fatalf("SearchVerses: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one search result for 'Allah' in TB")
	}
	for _, r := range results {
		if r.Text == "" {
			t.Errorf("empty text in result: %+v", r)
		}
	}
}

func TestBotRepository_SearchVerses_NoMatch(t *testing.T) {
	db, q := newBotTestDB(t)
	repo := NewBotRepository(db, q)

	results, err := repo.SearchVerses(context.Background(), "TB", "xyzzy_nonexistent", 10)
	if err != nil {
		t.Fatalf("SearchVerses: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results, got %d", len(results))
	}
}

func TestBotRepository_SearchVerses_Limit(t *testing.T) {
	db, q := newBotTestDB(t)
	repo := NewBotRepository(db, q)

	for i := range 5 {
		if _, err := db.ExecContext(context.Background(),
			"INSERT INTO verse_fts (bible_version, book_id, chapter, verse, text) VALUES (?, ?, ?, ?, ?)",
			"TB", "1", "1", "1", "Allah test verse"); err != nil {
			t.Fatalf("insert fts verse %d: %v", i, err)
		}
	}

	results, err := repo.SearchVerses(context.Background(), "TB", "Allah", 2)
	if err != nil {
		t.Fatalf("SearchVerses: %v", err)
	}
	if len(results) > 2 {
		t.Errorf("expected at most 2 results with limit=2, got %d", len(results))
	}
}

func TestBotRepository_GetFTSFingerprint_NotFound(t *testing.T) {
	db, q := newBotTestDB(t)
	repo := NewBotRepository(db, q)

	_, err := repo.GetFTSFingerprint(context.Background(), "TB")
	if err == nil {
		t.Fatal("expected error for non-existent fingerprint")
	}
}

func TestBotRepository_SetAndGetFTSFingerprint(t *testing.T) {
	db, q := newBotTestDB(t)
	repo := NewBotRepository(db, q)

	if err := repo.SetFTSFingerprint(context.Background(), "TB", "abc123", "/path/to/tb.sqlite"); err != nil {
		t.Fatalf("SetFTSFingerprint: %v", err)
	}

	fp, err := repo.GetFTSFingerprint(context.Background(), "TB")
	if err != nil {
		t.Fatalf("GetFTSFingerprint: %v", err)
	}
	if fp != "abc123" {
		t.Errorf("expected abc123, got %s", fp)
	}

	// Upsert — update existing.
	if err := repo.SetFTSFingerprint(context.Background(), "TB", "def456", "/new/path.sqlite"); err != nil {
		t.Fatalf("SetFTSFingerprint (update): %v", err)
	}

	fp, err = repo.GetFTSFingerprint(context.Background(), "TB")
	if err != nil {
		t.Fatalf("GetFTSFingerprint after update: %v", err)
	}
	if fp != "def456" {
		t.Errorf("expected def456, got %s", fp)
	}

	// Two versions coexist independently.
	if err := repo.SetFTSFingerprint(context.Background(), "BIS", "789xyz", "/path/to/bis.sqlite"); err != nil {
		t.Fatalf("SetFTSFingerprint (BIS): %v", err)
	}
	fp, _ = repo.GetFTSFingerprint(context.Background(), "BIS")
	if fp != "789xyz" {
		t.Errorf("expected 789xyz, got %s", fp)
	}
	// TB unchanged.
	fp, _ = repo.GetFTSFingerprint(context.Background(), "TB")
	if fp != "def456" {
		t.Errorf("expected def456, got %s", fp)
	}
}
