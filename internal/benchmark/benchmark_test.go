// Package benchmark measures real-world database performance against the actual
// TB Bible database (assets/alkitab-tb.sqlite), verifying the spec's latency
// targets: verse lookup < 200 µs, FTS search < 1000 µs, cache hit < 10 µs.
//
// All benchmarks use the real alkitab-tb.sqlite (31084 verses, 66 books) so
// results reflect production performance. Setup (opening DB, populating FTS) is
// excluded from measured time via b.ResetTimer().
package benchmark

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/gfdioni/alkitab-bot/internal/cache"
	"github.com/gfdioni/alkitab-bot/internal/database"
	"github.com/gfdioni/alkitab-bot/internal/repository"
)

// BenchmarkVerseLookup measures GetVerse for a single verse (Yohanes 3:16).
// Target: < 200 µs per op.
func BenchmarkVerseLookup(b *testing.B) {
	db, q, err := database.OpenBible("../../assets/alkitab-tb.sqlite")
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()

	repo := repository.NewBibleRepository(q)
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := repo.GetVerse(ctx, 43, 3, 16)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkChapterLookup measures GetChapter for a full chapter (Mazmur 23, ~6
// verses). No explicit spec target, included as a reference baseline.
func BenchmarkChapterLookup(b *testing.B) {
	db, q, err := database.OpenBible("../../assets/alkitab-tb.sqlite")
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()

	repo := repository.NewBibleRepository(q)
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := repo.GetChapter(ctx, 19, 23)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkBookLookup measures GetBookByName for "Yohanes" (case-insensitive
// lookup via sqlite COLLATE NOCASE on the book name). No explicit spec target,
// included as a reference baseline.
func BenchmarkBookLookup(b *testing.B) {
	db, q, err := database.OpenBible("../../assets/alkitab-tb.sqlite")
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()

	repo := repository.NewBibleRepository(q)
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := repo.GetBookByName(ctx, "Yohanes")
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkFTSSearch measures SearchVerses FTS5 full-text search for "kasih"
// (broad term, many matches). Requires a populated verse_fts table in a temp
// bot database. Target: < 1000 µs per op.
func BenchmarkFTSSearch(b *testing.B) {
	bibleDB, bibleQ, err := database.OpenBible("../../assets/alkitab-tb.sqlite")
	if err != nil {
		b.Fatal(err)
	}
	defer bibleDB.Close()

	bibleRepo := repository.NewBibleRepository(bibleQ)
	ctx := context.Background()

	// Create a temp bot database and populate FTS index for the TB version.
	botPath := filepath.Join(b.TempDir(), "bot.sqlite")
	botDB, botQ, err := database.OpenBot(ctx, botPath)
	if err != nil {
		b.Fatal(err)
	}
	defer botDB.Close()

	botRepo := repository.NewBotRepository(botDB, botQ)

	// Populate FTS index using the transactional bulk method.
	verses, err := bibleRepo.ListAllVerses(ctx)
	if err != nil {
		b.Fatal(err)
	}
	ftsVerses := make([]repository.FTSVerse, len(verses))
	for i, v := range verses {
		ftsVerses[i] = repository.FTSVerse{
			BookID:  v.BookID,
			Chapter: v.Chapter,
			Verse:   v.Verse,
			Text:    v.Text,
		}
	}
	if err := botRepo.ReplaceFTSForVersion(ctx, "TB", ftsVerses); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := botRepo.SearchVerses(ctx, "TB", "kasih", 10)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkVerseLookupCached measures the cache-hit path: a pre-populated
// LRUCache returns a cached verse without touching the database.
// Target: < 10 µs per op.
func BenchmarkVerseLookupCached(b *testing.B) {
	bibleDB, bibleQ, err := database.OpenBible("../../assets/alkitab-tb.sqlite")
	if err != nil {
		b.Fatal(err)
	}
	defer bibleDB.Close()

	bibleRepo := repository.NewBibleRepository(bibleQ)
	ctx := context.Background()

	c, err := cache.NewLRUCache(1000)
	if err != nil {
		b.Fatal(err)
	}

	// Populate cache with a real verse from the database.
	key := "lookup:TB:Yohanes 3:16"
	verse, err := bibleRepo.GetVerse(ctx, 43, 3, 16)
	if err != nil {
		b.Fatal(err)
	}
	c.Set(key, verse)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, ok := c.Get(key)
		if !ok {
			b.Fatal("cache miss")
		}
	}
}
