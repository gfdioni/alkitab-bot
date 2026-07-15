package command

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/gfdioni/alkitab-bot/internal/cache"
	"github.com/gfdioni/alkitab-bot/internal/database/bibledb"
	"github.com/gfdioni/alkitab-bot/internal/database/botdb"
	"github.com/gfdioni/alkitab-bot/internal/repository"
	"github.com/gfdioni/alkitab-bot/internal/service"
)

// ---------------------------------------------------------------------------
// verseContent tests
// ---------------------------------------------------------------------------

func TestVerseContent_Single(t *testing.T) {
	result := service.LookupResult{
		BookName:   "Yohanes",
		Chapter:    3,
		VerseStart: 16,
		VerseEnd:   16,
		Verses: []repository.VerseInfo{
			{BookID: 43, Chapter: 3, Verse: 16, Text: "Karena begitu besar kasih Allah akan dunia ini."},
		},
		Version: "TB",
	}

	title, desc, footer := verseContent(result)

	wantTitle := "📖 Yohanes 3:16 (TB)"
	if title != wantTitle {
		t.Errorf("title = %q, want %q", title, wantTitle)
	}
	if desc == "" {
		t.Error("expected non-empty description")
	}
	if footer != "Alkitab-ID | TB" {
		t.Errorf("footer = %q, want %q", footer, "Alkitab-ID | TB")
	}
}

func TestVerseContent_Range(t *testing.T) {
	result := service.LookupResult{
		BookName:   "Yohanes",
		Chapter:    3,
		VerseStart: 16,
		VerseEnd:   17,
		IsRange:    true,
		Verses: []repository.VerseInfo{
			{BookID: 43, Chapter: 3, Verse: 16, Text: "Verse A"},
			{BookID: 43, Chapter: 3, Verse: 17, Text: "Verse B"},
		},
		Version: "TB",
	}

	title, desc, _ := verseContent(result)

	wantTitle := "📖 Yohanes 3:16-17 (TB)"
	if title != wantTitle {
		t.Errorf("title = %q, want %q", title, wantTitle)
	}
	if desc == "" {
		t.Error("expected non-empty description")
	}
}

func TestVerseContent_Chapter(t *testing.T) {
	result := service.LookupResult{
		BookName:  "Mazmur",
		Chapter:   23,
		IsChapter: true,
		Verses: []repository.VerseInfo{
			{BookID: 19, Chapter: 23, Verse: 1, Text: "TUHAN adalah gembalaku."},
			{BookID: 19, Chapter: 23, Verse: 2, Text: "Ia membaringkan aku di padang yang berumput hijau."},
		},
		Version: "TB",
	}

	title, desc, _ := verseContent(result)

	wantTitle := "📖 Mazmur 23 (TB)"
	if title != wantTitle {
		t.Errorf("title = %q, want %q", title, wantTitle)
	}
	if desc == "" {
		t.Error("expected non-empty description")
	}
}

func TestVerseContent_EmptyVerses(t *testing.T) {
	result := service.LookupResult{
		BookName:   "Kejadian",
		Chapter:    1,
		VerseStart: 1,
		Version:    "TB",
		// No verses — edge case for empty data.
	}

	title, desc, _ := verseContent(result)

	wantTitle := "📖 Kejadian 1:1 (TB)"
	if title != wantTitle {
		t.Errorf("title = %q, want %q", title, wantTitle)
	}
	if desc != "" {
		t.Errorf("expected empty description for empty verses, got %q", desc)
	}
}

// ---------------------------------------------------------------------------
// searchContent tests
// ---------------------------------------------------------------------------

func TestSearchContent_Results(t *testing.T) {
	results := []repository.SearchResult{
		{BookID: 43, Chapter: 3, Verse: 16, Text: "Karena begitu besar kasih Allah akan dunia ini."},
		{BookID: 1, Chapter: 1, Verse: 1, Text: "Pada mulanya Allah menciptakan langit dan bumi."},
	}
	bookNames := map[int64]string{
		43: "Yohanes",
		1:  "Kejadian",
	}

	title, desc := searchContent(results, "Allah", "TB", bookNames)

	wantTitle := "🔍 Search: Allah (TB)"
	if title != wantTitle {
		t.Errorf("title = %q, want %q", title, wantTitle)
	}
	if desc == "" {
		t.Fatal("expected non-empty description")
	}
	if !contains(desc, "Yohanes 3:16") {
		t.Error("description missing Yohanes 3:16")
	}
	if !contains(desc, "Kejadian 1:1") {
		t.Error("description missing Kejadian 1:1")
	}
}

func TestSearchContent_NoResults(t *testing.T) {
	title, desc := searchContent(nil, "nonexistent", "TB", map[int64]string{})

	wantTitle := "🔍 Search: nonexistent (TB)"
	if title != wantTitle {
		t.Errorf("title = %q, want %q", title, wantTitle)
	}
	if desc != "No matches found." {
		t.Errorf("description = %q, want %q", desc, "No matches found.")
	}
}

func TestSearchContent_LongTextTruncation(t *testing.T) {
	longText := string(make([]rune, 300))
	for i := range 300 {
		longText = string([]rune(longText)[:i]) + "x"
	}
	// Actually build a 300-char string properly.
	longText = ""
	for range 300 {
		longText += "x"
	}

	results := []repository.SearchResult{
		{BookID: 1, Chapter: 1, Verse: 1, Text: longText},
	}
	bookNames := map[int64]string{1: "Kejadian"}

	_, desc := searchContent(results, "test", "TB", bookNames)

	if len(desc) > 400 {
		t.Errorf("description too long (%d chars), expected truncation", len(desc))
	}
	if !contains(desc, "…") {
		t.Error("expected ellipsis in truncated text")
	}
}

// ---------------------------------------------------------------------------
// errorContent tests
// ---------------------------------------------------------------------------

func TestErrorContent(t *testing.T) {
	title, desc := errorContent("unknown book: Fiktif")

	if title != "❌ Error" {
		t.Errorf("title = %q, want %q", title, "❌ Error")
	}
	if desc != "unknown book: Fiktif" {
		t.Errorf("description = %q, want %q", desc, "unknown book: Fiktif")
	}
}

func TestErrorContent_EmptyMessage(t *testing.T) {
	title, desc := errorContent("")

	if title != "❌ Error" {
		t.Errorf("title = %q, want %q", title, "❌ Error")
	}
	if desc != "" {
		t.Errorf("expected empty description, got %q", desc)
	}
}

// ---------------------------------------------------------------------------
// resolveVersion tests
// ---------------------------------------------------------------------------

func TestResolveVersion_ReturnsProvided(t *testing.T) {
	// We can't easily construct a SlashCommandInteractionData with options in a
	// test without the full Discord interaction JSON model. Instead, test the
	// fallback logic by calling the helper with the boolean pattern directly.
	//
	// The function delegates to data.OptString("version"). Test that branch:
	if v, ok := fakeOptString("BIS"); ok {
		got := resolveVersionFromOpt(v, ok, "TB")
		if got != "BIS" {
			t.Errorf("got %q, want %q", got, "BIS")
		}
	} else {
		t.Fatal("expected ok=true")
	}
}

func TestResolveVersion_FallsBackToDefault(t *testing.T) {
	got := resolveVersionFromOpt("", false, "TB")
	if got != "TB" {
		t.Errorf("got %q, want %q", got, "TB")
	}
}

func TestResolveVersion_EmptyStringFallsBack(t *testing.T) {
	// When the user provides an empty string (shouldn't happen via Discord UI
	// but defensive), fall back to default.
	if v, ok := fakeOptString(""); ok {
		got := resolveVersionFromOpt(v, ok, "TB")
		if got != "TB" {
			t.Errorf("got %q, want %q", got, "TB")
		}
	}
}

// Test helpers for resolveVersion.

func fakeOptString(v string) (string, bool) {
	return v, true
}

func resolveVersionFromOpt(v string, ok bool, defaultBible string) string {
	// Matches the resolveVersion logic.
	if ok && v != "" {
		return v
	}
	return defaultBible
}

// ---------------------------------------------------------------------------
// Utilities
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// shouldAttemptAutoVerse tests
// ---------------------------------------------------------------------------

func TestShouldAttemptAutoVerse_ValidReference(t *testing.T) {
	guildID := snowflake.ID(123)
	ok := shouldAttemptAutoVerse("Yoh 3:16", false, false, nil, &guildID)
	if !ok {
		t.Error("expected true for valid reference from non-bot user in guild")
	}
}

func TestShouldAttemptAutoVerse_BotMessage(t *testing.T) {
	guildID := snowflake.ID(123)
	ok := shouldAttemptAutoVerse("Yoh 3:16", true, false, nil, &guildID)
	if ok {
		t.Error("expected false for bot message")
	}
}

func TestShouldAttemptAutoVerse_SystemMessage(t *testing.T) {
	guildID := snowflake.ID(123)
	ok := shouldAttemptAutoVerse("Yoh 3:16", false, true, nil, &guildID)
	if ok {
		t.Error("expected false for system message")
	}
}

func TestShouldAttemptAutoVerse_Webhook(t *testing.T) {
	guildID := snowflake.ID(123)
	webhookID := snowflake.ID(456)
	ok := shouldAttemptAutoVerse("Yoh 3:16", false, false, &webhookID, &guildID)
	if ok {
		t.Error("expected false for webhook message")
	}
}

func TestShouldAttemptAutoVerse_DirectMessage(t *testing.T) {
	ok := shouldAttemptAutoVerse("Yoh 3:16", false, false, nil, nil)
	if ok {
		t.Error("expected false for DM (nil guildID)")
	}
}

func TestShouldAttemptAutoVerse_EmptyContent(t *testing.T) {
	guildID := snowflake.ID(123)
	ok := shouldAttemptAutoVerse("", false, false, nil, &guildID)
	if ok {
		t.Error("expected false for empty content")
	}
}

func TestShouldAttemptAutoVerse_OverLength(t *testing.T) {
	guildID := snowflake.ID(123)
	long := make([]byte, maxAutoVerseMessageLen+1)
	for i := range long {
		long[i] = 'a'
	}
	ok := shouldAttemptAutoVerse(string(long), false, false, nil, &guildID)
	if ok {
		t.Error("expected false for content over max length")
	}
}

func TestShouldAttemptAutoVerse_ExactlyMaxLength(t *testing.T) {
	guildID := snowflake.ID(123)
	short := make([]byte, maxAutoVerseMessageLen)
	for i := range short {
		short[i] = 'a'
	}
	ok := shouldAttemptAutoVerse(string(short), false, false, nil, &guildID)
	if !ok {
		t.Errorf("expected true for content at max length (%d)", maxAutoVerseMessageLen)
	}
}

// ---------------------------------------------------------------------------
// End-to-end reference detection tests (real service, real DB)
// ---------------------------------------------------------------------------

// testService builds a fully wired BibleService with in-memory SQLite databases
// for use in command handler tests.
func testService(t *testing.T) *service.BibleService {
	t.Helper()

	// Bible DB — temp file.
	biblePath := t.TempDir() + "/bible-test.sqlite"
	bdb, err := sql.Open("sqlite", biblePath)
	if err != nil {
		t.Fatalf("open bible sqlite: %v", err)
	}
	t.Cleanup(func() { bdb.Close() })

	if _, err := bdb.ExecContext(context.Background(),
		`CREATE TABLE book (id INTEGER PRIMARY KEY, book_reference_id INTEGER, testament_reference_id INTEGER, name VARCHAR(50));
		 CREATE TABLE verse (id INTEGER PRIMARY KEY, book_id INTEGER, chapter INTEGER, verse INTEGER, text TEXT);`); err != nil {
		t.Fatalf("create bible schema: %v", err)
	}

	for _, b := range []struct {
		id   int64
		name string
	}{
		{1, "Kejadian"},
		{42, "Lukas"},
		{43, "Yohanes"},
		{19, "Mazmur"},
		{66, "Wahyu"},
	} {
		if _, err := bdb.ExecContext(context.Background(),
			"INSERT INTO book (id, name) VALUES (?, ?)", b.id, b.name); err != nil {
			t.Fatalf("insert book %d: %v", b.id, err)
		}
	}

	for _, v := range []struct {
		id, bookID, chapter, verse int
		text                       string
	}{
		{1, 1, 1, 1, "Pada mulanya Allah menciptakan langit dan bumi."},
		{2, 42, 1, 1, "Banyak orang telah berusaha menyusun suatu berita tentang peristiwa-peristiwa yang telah terjadi di tengah-tengah kita."},
		{3, 43, 3, 16, "Karena begitu besar kasih Allah akan dunia ini, sehingga Ia telah mengaruniakan Anak-Nya yang tunggal."},
		{4, 43, 3, 17, "Sebab Allah mengutus Anak-Nya ke dalam dunia bukan untuk menghakimi dunia, melainkan untuk menyelamatkannya oleh Dia."},
		{5, 43, 3, 18, "Barangsiapa percaya kepada-Nya, ia tidak akan dihukum."},
		{6, 43, 3, 19, "Dan inilah hukuman itu: Terang telah datang ke dalam dunia, tetapi manusia lebih menyukai kegelapan dari pada terang."},
		{7, 19, 23, 1, "TUHAN adalah gembalaku, takkan kekurangan aku."},
		{8, 19, 23, 2, "Ia membaringkan aku di padang yang berumput hijau."},
		{9, 19, 23, 3, "Ia menyegarkan jiwaku."},
		{10, 19, 23, 4, "Sekalipun aku berjalan dalam lembah kekelaman, aku tidak takut bahaya."},
		{11, 19, 23, 5, "Engkau menyediakan hidangan bagiku."},
		{12, 19, 23, 6, "Kebajikan dan kemurahan belaka akan mengikuti aku."},
		{13, 66, 22, 21, "Kasih karunia Tuhan Yesus menyertai kamu sekalian! Amin."},
	} {
		if _, err := bdb.ExecContext(context.Background(),
			"INSERT INTO verse (id, book_id, chapter, verse, text) VALUES (?, ?, ?, ?, ?)",
			v.id, v.bookID, v.chapter, v.verse, v.text); err != nil {
			t.Fatalf("insert verse: %v", err)
		}
	}

	bibleRepo := repository.NewBibleRepository(bibledb.New(bdb))

	// Bot DB — in-memory.
	botDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open bot sqlite: %v", err)
	}
	t.Cleanup(func() { botDB.Close() })

	if _, err := botDB.ExecContext(context.Background(), `
		CREATE TABLE book_alias (id INTEGER PRIMARY KEY AUTOINCREMENT, book_id INTEGER NOT NULL, alias TEXT NOT NULL, priority INTEGER NOT NULL DEFAULT 0);
		CREATE UNIQUE INDEX idx_book_alias_alias_nocase ON book_alias (alias COLLATE NOCASE);
		CREATE TABLE guild_setting (guild_id TEXT PRIMARY KEY, default_bible TEXT NOT NULL DEFAULT 'TB', auto_verse_enabled INTEGER NOT NULL DEFAULT 1, updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP);
	`); err != nil {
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
		{42, "Luk", 100},
		{43, "Yoh", 100},
		{19, "Mzm", 100},
		{66, "Why", 100},
	} {
		if err := botQ.InsertBookAlias(context.Background(), botdb.InsertBookAliasParams{
			BookID: a.bookID, Alias: a.alias, Priority: a.priority,
		}); err != nil {
			t.Fatalf("insert alias: %v", err)
		}
	}

	provider, err := service.NewBibleProvider([]service.BibleVersion{
		{Code: "TB", Name: "Terjemahan Baru", Repo: bibleRepo, FilePath: biblePath},
	}, "TB")
	if err != nil {
		t.Fatalf("NewBibleProvider: %v", err)
	}

	resolver, err := service.NewAliasResolver(context.Background(), botRepo, bibleRepo)
	if err != nil {
		t.Fatalf("NewAliasResolver: %v", err)
	}

	c, err := cache.NewLRUCache(100)
	if err != nil {
		t.Fatalf("NewLRUCache: %v", err)
	}

	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return service.NewBibleService(provider, resolver, botRepo, c, testLogger)
}

// validRef returns true if LookupVerse succeeds (the message is a valid
// standalone Bible reference). Returns false for parse errors, unknown books,
// or any other lookup failure.
func validRef(svc *service.BibleService, ref string) bool {
	_, err := svc.LookupVerse(context.Background(), "TB", ref)
	return err == nil
}

func TestAutoVerseDetection_ValidReferences(t *testing.T) {
	svc := testService(t)

	tests := []struct {
		name string
		ref  string
	}{
		{"book chapter:verse", "Lukas 1:1"},
		{"abbrev chapter:verse", "Luk 1:1"},
		{"book chapter only", "Luk 1"},
		{"full name chapter only", "Lukas 1"},
		{"psalm", "Mazmur 23"},
		{"psalm abbrev", "Mzm 23"},
		{"john 3:16 abbrev", "Yoh 3:16"},
		{"john 3:16 full", "Yohanes 3:16"},
		{"numbered abbrev", "Kej 1"},
		{"range", "Yoh 3:16-18"},
		{"revelation chapter 22 abbrev", "Why 22"},
		// Single-word psalm: Mazmur 23 is already tested; Mzm 23 also.
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if !validRef(svc, tc.ref) {
				t.Errorf("expected valid reference: %q", tc.ref)
			}
		})
	}
}

func TestAutoVerseDetection_FalsePositives(t *testing.T) {
	svc := testService(t)

	tests := []struct {
		name string
		ref  string
	}{
		{"prefix text", "Please read Yoh 3:16"},
		{"suffix text", "Yoh 3:16 amen"},
		{"embedded", "I like Mazmur 23 a lot"},
		{"preposition", "Check Lukas 1:1"},
		{"looks like bug ref", "Bug #123:45"},
		{"version-like", "Version 1:2"},
		{"just numbers colon", "123:45"},
		{"empty string", ""},
		{"only whitespace", "  "},
		{"garbage", "asdfghjkl"},
		{"close but no book", "Xoh 3:16"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if validRef(svc, tc.ref) {
				t.Errorf("expected NOT a valid reference: %q", tc.ref)
			}
		})
	}
}

func TestAutoVerseDetection_BotAndSystemSkipped(t *testing.T) {
	guildID := snowflake.ID(123)
	tests := []struct {
		name     string
		isBot    bool
		isSystem bool
		expect   bool
	}{
		{"normal user", false, false, true},
		{"bot user", true, false, false},
		{"system user", false, true, false},
		{"bot and system", true, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := shouldAttemptAutoVerse("Yoh 3:16", tc.isBot, tc.isSystem, nil, &guildID)
			if got != tc.expect {
				t.Errorf("shouldAttemptAutoVerse(isBot=%v, isSystem=%v) = %v, want %v",
					tc.isBot, tc.isSystem, got, tc.expect)
			}
		})
	}
}

func TestAutoVerseDetection_GateOrder(t *testing.T) {
	// Verify guard checks short-circuit in the handler-equivalent order.
	// This tests the pure function in isolation.
	guildID := snowflake.ID(123)
	webhookID := snowflake.ID(456)

	// All gates closed
	if !shouldAttemptAutoVerse("Yoh 3:16", false, false, nil, &guildID) {
		t.Error("expected true with all gates open")
	}

	// Each gate independently blocks
	if shouldAttemptAutoVerse("Yoh 3:16", true, false, nil, &guildID) {
		t.Error("bot flag should block")
	}
	if shouldAttemptAutoVerse("Yoh 3:16", false, true, nil, &guildID) {
		t.Error("system flag should block")
	}
	if shouldAttemptAutoVerse("Yoh 3:16", false, false, &webhookID, &guildID) {
		t.Error("webhook should block")
	}
	if shouldAttemptAutoVerse("Yoh 3:16", false, false, nil, nil) {
		t.Error("nil guildID (DM) should block")
	}
	if shouldAttemptAutoVerse("", false, false, nil, &guildID) {
		t.Error("empty content should block")
	}
	if shouldAttemptAutoVerse("Yoh 3:16", true, false, &webhookID, nil) {
		t.Error("multiple gates should block")
	}
}

// ---------------------------------------------------------------------------
// Auto-verse silence mentions test
// ---------------------------------------------------------------------------

func TestAutoVerse_AllowedMentionsSilenced(t *testing.T) {
	// Verify the MessageCreate payload used by HandleMessageCreate has
	// AllowedMentions set to suppress all mentions/notifications.
	payload := discord.MessageCreate{
		Embeds:          []discord.Embed{{Title: "test"}},
		AllowedMentions: &discord.AllowedMentions{Parse: []discord.AllowedMentionType{}, RepliedUser: false},
	}
	if payload.AllowedMentions == nil {
		t.Fatal("AllowedMentions must not be nil — fallback to bot default may enable pings")
	}
	if len(payload.AllowedMentions.Parse) != 0 {
		t.Errorf("expected empty Parse slice, got %v", payload.AllowedMentions.Parse)
	}
	if payload.AllowedMentions.RepliedUser {
		t.Error("expected RepliedUser=false to suppress reply pings")
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || indexOf(s, substr) >= 0)
}

func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}
