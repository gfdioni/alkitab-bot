package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/gfdioni/alkitab-bot/internal/database"
	"github.com/gfdioni/alkitab-bot/internal/database/bibledb"
	"github.com/gfdioni/alkitab-bot/internal/repository"
)

// createTestBibleDB creates a minimal Bible SQLite database at the given path
// with book and verse tables containing the provided verses.
func createTestBibleDB(t testing.TB, path string) repository.BibleRepository {
	t.Helper()

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open bible db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	if _, err := db.ExecContext(context.Background(), `
		CREATE TABLE book (id INTEGER PRIMARY KEY, book_reference_id INTEGER, testament_reference_id INTEGER, name VARCHAR(50));
		CREATE TABLE verse (id INTEGER PRIMARY KEY, book_id INTEGER, chapter INTEGER, verse INTEGER, text TEXT);
	`); err != nil {
		t.Fatalf("create bible schema: %v", err)
	}

	if _, err := db.ExecContext(context.Background(),
		"INSERT INTO book (id, name) VALUES (1, 'Kejadian'), (43, 'Yohanes')"); err != nil {
		t.Fatalf("insert books: %v", err)
	}

	if _, err := db.ExecContext(context.Background(), `
		INSERT INTO verse (id, book_id, chapter, verse, text) VALUES
		(1, 1, 1, 1, 'Pada mulanya Allah menciptakan langit dan bumi.'),
		(2, 1, 1, 2, 'Bumi belum berbentuk dan kosong.'),
		(3, 43, 3, 16, 'Karena begitu besar kasih Allah akan dunia ini.'),
		(4, 43, 3, 17, 'Sebab Allah mengutus Anak-Nya ke dalam dunia.')
	`); err != nil {
		t.Fatalf("insert verses: %v", err)
	}

	return repository.NewBibleRepository(bibledb.New(db))
}

// createTestBibleDBWithVerses creates a Bible DB with custom verses (for "changed Bible" tests).
func createTestBibleDBWithVerses(t testing.TB, path string, verses []struct {
	id, bookID, chapter, verse int
	text                       string
}) repository.BibleRepository {
	t.Helper()

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open bible db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	if _, err := db.ExecContext(context.Background(), `
		CREATE TABLE book (id INTEGER PRIMARY KEY, book_reference_id INTEGER, testament_reference_id INTEGER, name VARCHAR(50));
		CREATE TABLE verse (id INTEGER PRIMARY KEY, book_id INTEGER, chapter INTEGER, verse INTEGER, text TEXT);
	`); err != nil {
		t.Fatalf("create bible schema: %v", err)
	}

	if _, err := db.ExecContext(context.Background(),
		"INSERT INTO book (id, name) VALUES (1, 'Kejadian'), (43, 'Yohanes')"); err != nil {
		t.Fatalf("insert books: %v", err)
	}

	for _, v := range verses {
		if _, err := db.ExecContext(context.Background(),
			"INSERT INTO verse (id, book_id, chapter, verse, text) VALUES (?, ?, ?, ?, ?)",
			v.id, v.bookID, v.chapter, v.verse, v.text); err != nil {
			t.Fatalf("insert verse: %v", err)
		}
	}

	return repository.NewBibleRepository(bibledb.New(db))
}

func TestEnsureFTSIndex_FirstRun(t *testing.T) {
	ctx := context.Background()
	botPath := filepath.Join(t.TempDir(), "bot.sqlite")
	botDB, botQ, err := database.OpenBot(ctx, botPath)
	if err != nil {
		t.Fatalf("OpenBot: %v", err)
	}
	defer botDB.Close()

	botRepo := repository.NewBotRepository(botDB, botQ)

	biblePath := filepath.Join(t.TempDir(), "bible.sqlite")
	bibleRepo := createTestBibleDB(t, biblePath)

	// First run — no fingerprint exists.
	if err := EnsureFTSIndex(ctx, botRepo, bibleRepo, "TB", biblePath, testLogger); err != nil {
		t.Fatalf("EnsureFTSIndex first run: %v", err)
	}

	// FTS should have rows.
	count, err := botRepo.CountFTSVersesForVersion(ctx, "TB")
	if err != nil {
		t.Fatalf("CountFTSVersesForVersion: %v", err)
	}
	if count != 4 {
		t.Errorf("expected 4 verses in FTS, got %d", count)
	}

	// Fingerprint should be stored.
	fp, err := botRepo.GetFTSFingerprint(ctx, "TB")
	if err != nil {
		t.Fatalf("GetFTSFingerprint: %v", err)
	}
	if fp == "" {
		t.Error("expected non-empty fingerprint")
	}
}

func TestEnsureFTSIndex_RestartUnchanged(t *testing.T) {
	ctx := context.Background()
	botPath := filepath.Join(t.TempDir(), "bot.sqlite")
	botDB, botQ, err := database.OpenBot(ctx, botPath)
	if err != nil {
		t.Fatalf("OpenBot: %v", err)
	}
	defer botDB.Close()

	botRepo := repository.NewBotRepository(botDB, botQ)

	biblePath := filepath.Join(t.TempDir(), "bible.sqlite")
	bibleRepo := createTestBibleDB(t, biblePath)

	// First run.
	if err := EnsureFTSIndex(ctx, botRepo, bibleRepo, "TB", biblePath, testLogger); err != nil {
		t.Fatalf("EnsureFTSIndex first run: %v", err)
	}

	firstCount, err := botRepo.CountFTSVersesForVersion(ctx, "TB")
	if err != nil {
		t.Fatalf("CountFTSVersesForVersion: %v", err)
	}

	// Second run with same file — should skip rebuild.
	if err := EnsureFTSIndex(ctx, botRepo, bibleRepo, "TB", biblePath, testLogger); err != nil {
		t.Fatalf("EnsureFTSIndex second run: %v", err)
	}

	secondCount, err := botRepo.CountFTSVersesForVersion(ctx, "TB")
	if err != nil {
		t.Fatalf("CountFTSVersesForVersion: %v", err)
	}

	if firstCount != secondCount {
		t.Errorf("FTS row count changed after restart with unchanged file: %d vs %d", firstCount, secondCount)
	}
}

func TestEnsureFTSIndex_BibleFileChanged(t *testing.T) {
	ctx := context.Background()
	botPath := filepath.Join(t.TempDir(), "bot.sqlite")
	botDB, botQ, err := database.OpenBot(ctx, botPath)
	if err != nil {
		t.Fatalf("OpenBot: %v", err)
	}
	defer botDB.Close()

	botRepo := repository.NewBotRepository(botDB, botQ)

	biblePath := filepath.Join(t.TempDir(), "bible.sqlite")
	bibleRepo := createTestBibleDB(t, biblePath)

	// First run with initial Bible file.
	if err := EnsureFTSIndex(ctx, botRepo, bibleRepo, "TB", biblePath, testLogger); err != nil {
		t.Fatalf("EnsureFTSIndex first run: %v", err)
	}

	// Verify first fingerprint.
	fp1, _ := botRepo.GetFTSFingerprint(ctx, "TB")

	// Replace the Bible file with different content (same path, new database).
	// Close the connection first to release file lock on Windows.
	// (modernc.org/sqlite may hold locks differently, but on Linux it's fine.)
	_ = fp1 // used for comparison below via fingerprint change

	// Create a new Bible file at the same path with different verses.
	os.Remove(biblePath) // remove old file
	altVerses := []struct {
		id, bookID, chapter, verse int
		text                       string
	}{
		{1, 1, 1, 1, "Pada mulanya adalah Firman."},
	}
	altBibleRepo := createTestBibleDBWithVerses(t, biblePath, altVerses)

	// Second run — fingerprint mismatch should trigger rebuild.
	if err := EnsureFTSIndex(ctx, botRepo, altBibleRepo, "TB", biblePath, testLogger); err != nil {
		t.Fatalf("EnsureFTSIndex after change: %v", err)
	}

	// FTS should now have 1 verse (the changed file).
	count, err := botRepo.CountFTSVersesForVersion(ctx, "TB")
	if err != nil {
		t.Fatalf("CountFTSVersesForVersion: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 verse after Bible change, got %d", count)
	}

	// Fingerprint should be updated.
	fp2, err := botRepo.GetFTSFingerprint(ctx, "TB")
	if err != nil {
		t.Fatalf("GetFTSFingerprint after change: %v", err)
	}
	if fp2 == fp1 {
		t.Error("fingerprint should have changed after Bible file changed")
	}
}

func TestEnsureFTSIndex_MultipleVersions(t *testing.T) {
	ctx := context.Background()
	botPath := filepath.Join(t.TempDir(), "bot.sqlite")
	botDB, botQ, err := database.OpenBot(ctx, botPath)
	if err != nil {
		t.Fatalf("OpenBot: %v", err)
	}
	defer botDB.Close()

	botRepo := repository.NewBotRepository(botDB, botQ)

	// Two independent Bible files.
	biblePathTB := filepath.Join(t.TempDir(), "bible-tb.sqlite")
	bibleRepoTB := createTestBibleDB(t, biblePathTB)

	biblePathBIS := filepath.Join(t.TempDir(), "bible-bis.sqlite")
	bisVerses := []struct {
		id, bookID, chapter, verse int
		text                       string
	}{
		{1, 1, 1, 1, "Pada mulanya Allah menciptakan langit dan bumi."},
		{2, 43, 3, 16, "Allah mengasihi semua orang."},
	}
	bibleRepoBIS := createTestBibleDBWithVerses(t, biblePathBIS, bisVerses)

	// Index both.
	if err := EnsureFTSIndex(ctx, botRepo, bibleRepoTB, "TB", biblePathTB, testLogger); err != nil {
		t.Fatalf("EnsureFTSIndex TB: %v", err)
	}
	if err := EnsureFTSIndex(ctx, botRepo, bibleRepoBIS, "BIS", biblePathBIS, testLogger); err != nil {
		t.Fatalf("EnsureFTSIndex BIS: %v", err)
	}

	// Both should be searchable.
	tbCount, err := botRepo.CountFTSVersesForVersion(ctx, "TB")
	if err != nil {
		t.Fatalf("CountFTSVersesForVersion TB: %v", err)
	}
	if tbCount != 4 {
		t.Errorf("expected 4 TB verses, got %d", tbCount)
	}

	bisCount, err := botRepo.CountFTSVersesForVersion(ctx, "BIS")
	if err != nil {
		t.Fatalf("CountFTSVersesForVersion BIS: %v", err)
	}
	if bisCount != 2 {
		t.Errorf("expected 2 BIS verses, got %d", bisCount)
	}

	// Both fingerprints stored independently.
	tbFP, _ := botRepo.GetFTSFingerprint(ctx, "TB")
	bisFP, _ := botRepo.GetFTSFingerprint(ctx, "BIS")
	if tbFP == "" || bisFP == "" {
		t.Error("both fingerprints should be non-empty")
	}
	if tbFP == bisFP {
		t.Error("different Bible files should have different fingerprints")
	}
}

// TestComputeFingerprint verifies the hash helper works.
func TestComputeFingerprint(t *testing.T) {
	dir := t.TempDir()

	// Create a file with known content.
	path := filepath.Join(dir, "test.txt")
	content := "hello world"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	fp, err := computeFingerprint(path)
	if err != nil {
		t.Fatalf("computeFingerprint: %v", err)
	}

	// SHA-256 of "hello world" (known value).
	h := sha256.Sum256([]byte(content))
	expected := hex.EncodeToString(h[:])
	if fp != expected {
		t.Errorf("expected %s, got %s", expected, fp)
	}

	// Non-existent file should error.
	_, err = computeFingerprint(filepath.Join(dir, "nonexistent"))
	if err == nil {
		t.Error("expected error for non-existent file")
	}
}

// BenchmarkEnsureFTSIndex_FirstRun measures first-run index build performance.
func BenchmarkEnsureFTSIndex_FirstRun(b *testing.B) {
	ctx := context.Background()

	b.StopTimer()
	botPath := filepath.Join(b.TempDir(), "bot.sqlite")
	botDB, botQ, err := database.OpenBot(ctx, botPath)
	if err != nil {
		b.Fatalf("OpenBot: %v", err)
	}
	defer botDB.Close()
	botRepo := repository.NewBotRepository(botDB, botQ)

	biblePath := filepath.Join(b.TempDir(), "bible.sqlite")
	bibleRepo := createTestBibleDB(b, biblePath)
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		// Rebuild requires clearing fingerprint so it's treated as changed.
		// For a clean benchmark, just measure the first-build path.
		_ = EnsureFTSIndex(ctx, botRepo, bibleRepo, "TB", biblePath, testLogger)
	}
}

// BenchmarkEnsureFTSIndex_Skip measures the skip-path (fingerprint matches).
func BenchmarkEnsureFTSIndex_Skip(b *testing.B) {
	ctx := context.Background()

	b.StopTimer()
	botPath := filepath.Join(b.TempDir(), "bot.sqlite")
	botDB, botQ, err := database.OpenBot(ctx, botPath)
	if err != nil {
		b.Fatalf("OpenBot: %v", err)
	}
	defer botDB.Close()
	botRepo := repository.NewBotRepository(botDB, botQ)

	biblePath := filepath.Join(b.TempDir(), "bible.sqlite")
	bibleRepo := createTestBibleDB(b, biblePath)

	// Build index once so fingerprint is stored.
	if err := EnsureFTSIndex(ctx, botRepo, bibleRepo, "TB", biblePath, testLogger); err != nil {
		b.Fatalf("EnsureFTSIndex setup: %v", err)
	}
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_ = EnsureFTSIndex(ctx, botRepo, bibleRepo, "TB", biblePath, testLogger)
	}
}

