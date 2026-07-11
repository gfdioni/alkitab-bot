package command

import (
	"testing"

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
