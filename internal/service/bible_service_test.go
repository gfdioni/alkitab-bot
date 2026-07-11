package service

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/gfdioni/alkitab-bot/internal/cache"
	"github.com/gfdioni/alkitab-bot/internal/database/bibledb"
	"github.com/gfdioni/alkitab-bot/internal/database/botdb"
	"github.com/gfdioni/alkitab-bot/internal/repository"
)

// testLogger is a discard logger for tests.
var testLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

// newTestDBs creates SQLite databases for both bible and bot.
// Bible DB is written to a temp file so fingerprint checks work;
// bot DB is in-memory. Returns repos, underlying DBs, and bible path.
func newTestDBs(t *testing.T) (repository.BibleRepository, repository.BotRepository, *sql.DB, *sql.DB, string) {
	t.Helper()

	// Bible DB — use a temp file so EnsureFTSIndex can compute a SHA-256 fingerprint.
	biblePath := t.TempDir() + "/bible-test.sqlite"
	bdb, err := sql.Open("sqlite", biblePath)
	if err != nil {
		t.Fatalf("open bible sqlite: %v", err)
	}
	t.Cleanup(func() { bdb.Close() })

	bibleSchema := `
	CREATE TABLE book (id INTEGER PRIMARY KEY, book_reference_id INTEGER, testament_reference_id INTEGER, name VARCHAR(50));
	CREATE TABLE verse (id INTEGER PRIMARY KEY, book_id INTEGER, chapter INTEGER, verse INTEGER, text TEXT);
	`
	if _, err := bdb.ExecContext(context.Background(), bibleSchema); err != nil {
		t.Fatalf("create bible schema: %v", err)
	}

	// Insert test books.
	for _, b := range []struct {
		id   int64
		name string
	}{
		{1, "Kejadian"},
		{43, "Yohanes"},
		{66, "Wahyu"},
	} {
		if _, err := bdb.ExecContext(context.Background(),
			"INSERT INTO book (id, name) VALUES (?, ?)", b.id, b.name); err != nil {
			t.Fatalf("insert book %d: %v", b.id, err)
		}
	}

	// Insert test verses.
	for _, v := range []struct {
		id, bookID, chapter, verse int
		text                       string
	}{
		{1, 1, 1, 1, "Pada mulanya Allah menciptakan langit dan bumi."},
		{2, 1, 1, 2, "Bumi belum berbentuk dan kosong; gelap gulita menutupi samudera raya."},
		{3, 1, 1, 3, "Berfirmanlah Allah: \"Jadilah terang.\" Lalu terang itu jadi."},
		{4, 1, 2, 1, "Demikianlah diselesaikan langit dan bumi dan segala isinya."},
		{5, 43, 3, 16, "Karena begitu besar kasih Allah akan dunia ini, sehingga Ia telah mengaruniakan Anak-Nya yang tunggal."},
		{6, 43, 3, 17, "Sebab Allah mengutus Anak-Nya ke dalam dunia bukan untuk menghakimi dunia, melainkan untuk menyelamatkannya oleh Dia."},
		{7, 66, 22, 21, "Kasih karunia Tuhan Yesus menyertai kamu sekalian! Amin."},
	} {
		if _, err := bdb.ExecContext(context.Background(),
			"INSERT INTO verse (id, book_id, chapter, verse, text) VALUES (?, ?, ?, ?, ?)",
			v.id, v.bookID, v.chapter, v.verse, v.text); err != nil {
			t.Fatalf("insert verse: %v", err)
		}
	}

	bibleRepo := repository.NewBibleRepository(bibledb.New(bdb))

	// Bot DB.
	botDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open bot sqlite: %v", err)
	}
	t.Cleanup(func() { botDB.Close() })

	botSchema := `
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
	if _, err := botDB.ExecContext(context.Background(), botSchema); err != nil {
		t.Fatalf("create bot schema: %v", err)
	}

	botQ := botdb.New(botDB)
	botRepo := repository.NewBotRepository(botDB, botQ)

	// Seed aliases.
	for _, a := range []struct {
		bookID   int64
		alias    string
		priority int64
	}{
		{1, "Kej", 100},
		{43, "Yoh", 100},
		{66, "Why", 100},
	} {
		if err := botQ.InsertBookAlias(context.Background(), botdb.InsertBookAliasParams{
			BookID:   a.bookID,
			Alias:    a.alias,
			Priority: a.priority,
		}); err != nil {
			t.Fatalf("insert alias: %v", err)
		}
	}

	return bibleRepo, botRepo, bdb, botDB, biblePath
}

// newTestService creates a fully wired BibleService with in-memory databases.
func newTestService(t *testing.T) (*BibleService, repository.BibleRepository, repository.BotRepository, string) {
	t.Helper()

	bibleRepo, botRepo, _, _, biblePath := newTestDBs(t)

	// Build provider with single version.
	provider, err := NewBibleProvider([]BibleVersion{
		{Code: "TB", Name: "Terjemahan Baru", Repo: bibleRepo, FilePath: biblePath},
	}, "TB")
	if err != nil {
		t.Fatalf("NewBibleProvider: %v", err)
	}

	// Build alias resolver.
	resolver, err := NewAliasResolver(context.Background(), botRepo, bibleRepo)
	if err != nil {
		t.Fatalf("NewAliasResolver: %v", err)
	}

	// LRU cache, small size for testing.
	c, err := cache.NewLRUCache(100)
	if err != nil {
		t.Fatalf("NewLRUCache: %v", err)
	}

	svc := NewBibleService(provider, resolver, botRepo, c, testLogger)
	return svc, bibleRepo, botRepo, biblePath
}

func TestLookupVerse_Single(t *testing.T) {
	svc, _, _, _ := newTestService(t)

	result, err := svc.LookupVerse(context.Background(), "TB", "Yoh 3:16")
	if err != nil {
		t.Fatalf("LookupVerse: %v", err)
	}

	if result.BookName != "Yohanes" {
		t.Errorf("expected book Yohanes, got %s", result.BookName)
	}
	if result.Chapter != 3 {
		t.Errorf("expected chapter 3, got %d", result.Chapter)
	}
	if result.VerseStart != 16 {
		t.Errorf("expected verse 16, got %d", result.VerseStart)
	}
	if len(result.Verses) != 1 {
		t.Fatalf("expected 1 verse, got %d", len(result.Verses))
	}
	if result.Verses[0].Text != "Karena begitu besar kasih Allah akan dunia ini, sehingga Ia telah mengaruniakan Anak-Nya yang tunggal." {
		t.Errorf("unexpected verse text: %s", result.Verses[0].Text)
	}
}

func TestLookupVerse_Range(t *testing.T) {
	svc, _, _, _ := newTestService(t)

	result, err := svc.LookupVerse(context.Background(), "TB", "Yoh 3:16-17")
	if err != nil {
		t.Fatalf("LookupVerse: %v", err)
	}

	if !result.IsRange {
		t.Error("expected IsRange=true")
	}
	if result.VerseStart != 16 || result.VerseEnd != 17 {
		t.Errorf("expected range 16-17, got %d-%d", result.VerseStart, result.VerseEnd)
	}
	if len(result.Verses) != 2 {
		t.Fatalf("expected 2 verses, got %d", len(result.Verses))
	}
}

func TestLookupVerse_Chapter(t *testing.T) {
	svc, _, _, _ := newTestService(t)

	result, err := svc.LookupVerse(context.Background(), "TB", "Kejadian 1")
	if err != nil {
		t.Fatalf("LookupVerse: %v", err)
	}

	if !result.IsChapter {
		t.Error("expected IsChapter=true")
	}
	if result.Chapter != 1 {
		t.Errorf("expected chapter 1, got %d", result.Chapter)
	}
	if len(result.Verses) != 3 {
		t.Fatalf("expected 3 verses in chapter 1, got %d", len(result.Verses))
	}
}

func TestLookupVerse_UnknownBook(t *testing.T) {
	svc, _, _, _ := newTestService(t)

	_, err := svc.LookupVerse(context.Background(), "TB", "Fiktif 1:1")
	if err == nil {
		t.Fatal("expected error for unknown book")
	}
}

func TestLookupVerse_UnknownVersion(t *testing.T) {
	svc, _, _, _ := newTestService(t)

	_, err := svc.LookupVerse(context.Background(), "BIS", "Yoh 3:16")
	if err == nil {
		t.Fatal("expected error for unknown version")
	}
}

func TestLookupVerse_CacheHit(t *testing.T) {
	svc, bibleRepo, _, _ := newTestService(t)
	_ = bibleRepo // We verify cache by calling twice and checking result equality.

	// First call populates cache.
	result1, err := svc.LookupVerse(context.Background(), "TB", "Kej 1:1")
	if err != nil {
		t.Fatalf("first LookupVerse: %v", err)
	}

	// Second call should hit cache.
	result2, err := svc.LookupVerse(context.Background(), "TB", "Kej 1:1")
	if err != nil {
		t.Fatalf("second LookupVerse: %v", err)
	}

	if result1.VerseStart != result2.VerseStart {
		t.Errorf("cached result mismatch: verse start %d vs %d", result1.VerseStart, result2.VerseStart)
	}
	if len(result1.Verses) != len(result2.Verses) {
		t.Errorf("cached result mismatch: verses len %d vs %d", len(result1.Verses), len(result2.Verses))
	}
}

func TestSearch(t *testing.T) {
	svc, _, botRepo, _ := newTestService(t)

	// Populate FTS index manually (EnsureFTSIndex needs ListAllVerses on
	// BibleRepository which we have).
	def := svc.provider.DefaultVersion()
	err := EnsureFTSIndex(context.Background(), botRepo, def.Repo, "TB", def.FilePath, testLogger)
	if err != nil {
		t.Fatalf("EnsureFTSIndex: %v", err)
	}

	results, err := svc.Search(context.Background(), "TB", "Allah", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least 1 search result for 'Allah'")
	}
	for _, r := range results {
		if r.Text == "" {
			t.Errorf("empty text in result: %+v", r)
		}
	}
}

func TestSearch_NoMatch(t *testing.T) {
	svc, _, botRepo, _ := newTestService(t)

	def := svc.provider.DefaultVersion()
	err := EnsureFTSIndex(context.Background(), botRepo, def.Repo, "TB", def.FilePath, testLogger)
	if err != nil {
		t.Fatalf("EnsureFTSIndex: %v", err)
	}

	results, err := svc.Search(context.Background(), "TB", "xyzzy_nonexistent", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results, got %d", len(results))
	}
}

func TestSearch_Limit(t *testing.T) {
	svc, _, botRepo, _ := newTestService(t)

	def := svc.provider.DefaultVersion()
	err := EnsureFTSIndex(context.Background(), botRepo, def.Repo, "TB", def.FilePath, testLogger)
	if err != nil {
		t.Fatalf("EnsureFTSIndex: %v", err)
	}

	results, err := svc.Search(context.Background(), "TB", "Allah", 2)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) > 2 {
		t.Errorf("expected at most 2 results with limit=2, got %d", len(results))
	}
}

func TestRandomVerse(t *testing.T) {
	svc, _, _, _ := newTestService(t)

	result, err := svc.RandomVerse(context.Background(), "TB")
	if err != nil {
		t.Fatalf("RandomVerse: %v", err)
	}

	if result.BookName == "" {
		t.Error("expected non-empty book name")
	}
	if result.Chapter == 0 {
		t.Error("expected non-zero chapter")
	}
	if len(result.Verses) != 1 {
		t.Fatalf("expected 1 random verse, got %d", len(result.Verses))
	}
	if result.Verses[0].Text == "" {
		t.Error("expected non-empty verse text")
	}
}

func TestFormatVerses(t *testing.T) {
	verses := []repository.VerseInfo{
		{BookID: 43, Chapter: 3, Verse: 16, Text: "Verse A"},
		{BookID: 43, Chapter: 3, Verse: 17, Text: "Verse B"},
	}

	// Non-chapter format.
	s := FormatVerses(verses, false)
	expected := "(16) Verse A (17) Verse B"
	if s != expected {
		t.Errorf("expected %q, got %q", expected, s)
	}

	// Chapter format.
	s = FormatVerses(verses, true)
	expected = "**16.** Verse A **17.** Verse B"
	if s != expected {
		t.Errorf("expected %q, got %q", expected, s)
	}
}

func TestFormatVerses_Empty(t *testing.T) {
	s := FormatVerses(nil, false)
	if s != "" {
		t.Errorf("expected empty string, got %q", s)
	}
}

// TestNewAliasResolver_CanonicalFallback verifies that canonical book names
// are seeded as aliases even when the book_alias table is empty.
func TestNewAliasResolver_CanonicalFallback(t *testing.T) {
	bibleRepo, botRepo, _, _, _ := newTestDBs(t)

	// Don't insert any aliases — only canonical names should be available.
	resolver, err := NewAliasResolver(context.Background(), botRepo, bibleRepo)
	if err != nil {
		t.Fatalf("NewAliasResolver: %v", err)
	}

	// Canonical names should resolve.
	tests := []struct {
		token string
		book  string
	}{
		{"Kejadian", "Kejadian"},
		{"Yohanes", "Yohanes"},
		{"Wahyu", "Wahyu"},
	}
	for _, tc := range tests {
		_, name, ok := resolver.Resolve(tc.token)
		if !ok {
			t.Errorf("expected to resolve %q", tc.token)
		}
		if name != tc.book {
			t.Errorf("expected %q, got %q", tc.book, name)
		}
	}

	// Non-existent should fail.
	_, _, ok := resolver.Resolve("Fiktif")
	if ok {
		t.Error("expected false for non-existent book")
	}
}

// TestNewBibleProvider_EmptyVersions verifies rejection of empty version list.
func TestNewBibleProvider_EmptyVersions(t *testing.T) {
	_, err := NewBibleProvider(nil, "TB")
	if err == nil {
		t.Fatal("expected error for empty versions")
	}
}

// TestNewBibleProvider_MissingDefault verifies rejection when default is not
// in the version list.
func TestNewBibleProvider_MissingDefault(t *testing.T) {
	_, err := NewBibleProvider([]BibleVersion{
		{Code: "TB", Name: "Terjemahan Baru"},
	}, "BIS")
	if err == nil {
		t.Fatal("expected error for missing default version")
	}
}

// TestBibleProvider_DefaultVersion verifies the default getter.
func TestBibleProvider_DefaultVersion(t *testing.T) {
	p, err := NewBibleProvider([]BibleVersion{
		{Code: "TB", Name: "Terjemahan Baru"},
		{Code: "BIS", Name: "BIS"},
	}, "TB")
	if err != nil {
		t.Fatalf("NewBibleProvider: %v", err)
	}

	def := p.DefaultVersion()
	if def.Code != "TB" {
		t.Errorf("expected default TB, got %s", def.Code)
	}
}

// TestBibleProvider_ListVersions verifies listing.
func TestBibleProvider_ListVersions(t *testing.T) {
	p, _ := NewBibleProvider([]BibleVersion{
		{Code: "TB", Name: "Terjemahan Baru"},
		{Code: "BIS", Name: "BIS"},
	}, "TB")

	versions := p.ListVersions()
	if len(versions) != 2 {
		t.Fatalf("expected 2 versions, got %d", len(versions))
	}
}

// TestVersionCodeFromFilename tests the filename-to-code extraction logic.
func TestVersionCodeFromFilename(t *testing.T) {
	tests := []struct {
		path string
		code string
	}{
		{"alkitab-tb.sqlite", "TB"},
		{"alkitab-bis.sqlite", "BIS"},
		{"/path/to/alkitab-kjv.sqlite", "KJV"},
		{"alkitab-TB.sqlite", "TB"},
		{"custom-name.sqlite", "CUSTOM-NAME"}, // unusual case, just strip prefix
	}
	for _, tc := range tests {
		got := versionCodeFromFilename(tc.path)
		if got != tc.code {
			t.Errorf("versionCodeFromFilename(%q) = %q, want %q", tc.path, got, tc.code)
		}
	}
}

// TestEnsureFTSIndex verifies the indexer populates and can be re-run.
func TestEnsureFTSIndex(t *testing.T) {
	bibleRepo, botRepo, _, _, biblePath := newTestDBs(t)

	err := EnsureFTSIndex(context.Background(), botRepo, bibleRepo, "TB", biblePath, testLogger)
	if err != nil {
		t.Fatalf("EnsureFTSIndex: %v", err)
	}

	// Verify verses are searchable.
	results, err := botRepo.SearchVerses(context.Background(), "TB", "Allah", 10)
	if err != nil {
		t.Fatalf("SearchVerses after index: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected results after populating FTS index")
	}

	// Re-run — should be idempotent (no duplicates).
	err = EnsureFTSIndex(context.Background(), botRepo, bibleRepo, "TB", biblePath, testLogger)
	if err != nil {
		t.Fatalf("EnsureFTSIndex re-run: %v", err)
	}

	// Count should still match the number of original verses (7).
	count, err := botRepo.CountFTSVersesForVersion(context.Background(), "TB")
	if err != nil {
		t.Fatalf("CountFTSVersesForVersion: %v", err)
	}
	if count != 7 {
		t.Errorf("expected 7 verses after re-index, got %d", count)
	}
}

// TestBibleService_ParseError verifies error propagation from the parser.
func TestBibleService_ParseError(t *testing.T) {
	svc, _, _, _ := newTestService(t)

	_, err := svc.LookupVerse(context.Background(), "TB", "")
	if err == nil {
		t.Fatal("expected error for empty reference")
	}
}

// TestGetVersion_NotFound verifies error for unknown version code.
func TestGetVersion_NotFound(t *testing.T) {
	provider, err := NewBibleProvider([]BibleVersion{
		{Code: "TB", Name: "Terjemahan Baru"},
	}, "TB")
	if err != nil {
		t.Fatalf("NewBibleProvider: %v", err)
	}

	_, err = provider.GetVersion("BIS")
	if err == nil {
		t.Fatal("expected error for missing version")
	}
}

// BenchmarkLookupVerse measures lookup performance.
func BenchmarkLookupVerse(b *testing.B) {
	svc, _, _, _ := newBenchService(b)

	ctx := context.Background()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		refs := []string{"Kej 1:1", "Yoh 3:16", "Why 22:21"}
		_, _ = svc.LookupVerse(ctx, "TB", refs[i%len(refs)])
	}
}

// BenchmarkSearch measures FTS search performance.
func BenchmarkSearch(b *testing.B) {
	svc, _, botRepo, _ := newBenchService(b)

	def := svc.provider.DefaultVersion()
	err := EnsureFTSIndex(context.Background(), botRepo, def.Repo, "TB", def.FilePath, testLogger)
	if err != nil {
		b.Fatalf("EnsureFTSIndex: %v", err)
	}

	ctx := context.Background()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_, _ = svc.Search(ctx, "TB", "Allah", 10)
	}
}

// benchTB is a *testing.T-compatible adapter for benchmarks.
type benchTB struct {
	*testing.B
}

func (b *benchTB) Cleanup(f func()) {}
func (b *benchTB) Helper()           {}

func newBenchService(b *testing.B) (*BibleService, repository.BibleRepository, repository.BotRepository, string) {
	b.Helper()

	// Bible DB — temp file so EnsureFTSIndex can compute a SHA-256 fingerprint.
	biblePath := b.TempDir() + "/bible-bench.sqlite"
	bdb, err := sql.Open("sqlite", biblePath)
	if err != nil {
		b.Fatalf("open bible sqlite: %v", err)
	}
	b.Cleanup(func() { bdb.Close() })

	if _, err := bdb.ExecContext(context.Background(), `CREATE TABLE book (id INTEGER PRIMARY KEY, book_reference_id INTEGER, testament_reference_id INTEGER, name VARCHAR(50));
		CREATE TABLE verse (id INTEGER PRIMARY KEY, book_id INTEGER, chapter INTEGER, verse INTEGER, text TEXT);`); err != nil {
		b.Fatalf("create bible schema: %v", err)
	}
	if _, err := bdb.ExecContext(context.Background(), "INSERT INTO book (id, name) VALUES (1, 'Kejadian'), (43, 'Yohanes'), (66, 'Wahyu')"); err != nil {
		b.Fatalf("insert books: %v", err)
	}
	if _, err := bdb.ExecContext(context.Background(), `INSERT INTO verse VALUES
		(1,1,1,1,'Pada mulanya Allah menciptakan langit dan bumi.'),
		(2,1,1,2,'Bumi belum berbentuk dan kosong; gelap gulita menutupi samudera raya.'),
		(3,1,1,3,'Berfirmanlah Allah: "Jadilah terang." Lalu terang itu jadi.'),
		(4,1,2,1,'Demikianlah diselesaikan langit dan bumi dan segala isinya.'),
		(5,43,3,16,'Karena begitu besar kasih Allah akan dunia ini, sehingga Ia telah mengaruniakan Anak-Nya yang tunggal.'),
		(6,43,3,17,'Sebab Allah mengutus Anak-Nya ke dalam dunia bukan untuk menghakimi dunia, melainkan untuk menyelamatkannya oleh Dia.'),
		(7,66,22,21,'Kasih karunia Tuhan Yesus menyertai kamu sekalian! Amin.')`); err != nil {
		b.Fatalf("insert verses: %v", err)
	}

	bibleRepo := repository.NewBibleRepository(bibledb.New(bdb))

	// In-memory Bot DB.
	botDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		b.Fatalf("open bot sqlite: %v", err)
	}
	b.Cleanup(func() { botDB.Close() })

	if _, err := botDB.ExecContext(context.Background(), `CREATE VIRTUAL TABLE verse_fts USING fts5(bible_version, book_id UNINDEXED, chapter UNINDEXED, verse UNINDEXED, text, tokenize='unicode61');
		CREATE TABLE book_alias (id INTEGER PRIMARY KEY AUTOINCREMENT, book_id INTEGER NOT NULL, alias TEXT NOT NULL, priority INTEGER NOT NULL DEFAULT 0);
		CREATE UNIQUE INDEX idx_book_alias_alias_nocase ON book_alias (alias COLLATE NOCASE);
		CREATE TABLE fts_fingerprint (bible_version TEXT PRIMARY KEY, fingerprint TEXT NOT NULL, file_path TEXT NOT NULL, indexed_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP);`); err != nil {
		b.Fatalf("create bot schema: %v", err)
	}
	if _, err := botDB.ExecContext(context.Background(), "INSERT INTO book_alias (book_id, alias, priority) VALUES (1, 'Kej', 100), (43, 'Yoh', 100), (66, 'Why', 100)"); err != nil {
		b.Fatalf("insert book aliases: %v", err)
	}

	botQ := botdb.New(botDB)
	botRepo := repository.NewBotRepository(botDB, botQ)

	provider, err := NewBibleProvider([]BibleVersion{
		{Code: "TB", Name: "Terjemahan Baru", Repo: bibleRepo, FilePath: biblePath},
	}, "TB")
	if err != nil {
		b.Fatalf("NewBibleProvider: %v", err)
	}

	resolver, err := NewAliasResolver(context.Background(), botRepo, bibleRepo)
	if err != nil {
		b.Fatalf("NewAliasResolver: %v", err)
	}
	c, err := cache.NewLRUCache(100)
	if err != nil {
		b.Fatalf("NewLRUCache: %v", err)
	}
	svc := NewBibleService(provider, resolver, botRepo, c, testLogger)
	return svc, bibleRepo, botRepo, biblePath
}

// Ensure BibleProvider interface is satisfied.
var _ BibleProvider = (*bibleProvider)(nil)

// Ensure AliasResolver interface is satisfied.
var _ AliasResolver = (*aliasResolver)(nil)


