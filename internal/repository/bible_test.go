package repository

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/gfdioni/alkitab-bot/internal/database/bibledb"
)

func newBibleTestDB(t *testing.T) (*sql.DB, *bibledb.Queries) {
	t.Helper()

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open in-memory sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	schema := `
	CREATE TABLE book (id INTEGER PRIMARY KEY, book_reference_id INTEGER, testament_reference_id INTEGER, name VARCHAR(50));
	CREATE TABLE verse (id INTEGER PRIMARY KEY, book_id INTEGER, chapter INTEGER, verse INTEGER, text TEXT);
	`
	if _, err := db.ExecContext(context.Background(), schema); err != nil {
		t.Fatalf("create bible schema: %v", err)
	}

	for _, b := range []struct {
		id   int64
		name string
	}{
		{1, "Kejadian"},
		{2, "Keluaran"},
		{66, "Wahyu"},
	} {
		if _, err := db.ExecContext(context.Background(),
			"INSERT INTO book (id, name) VALUES (?, ?)", b.id, b.name); err != nil {
			t.Fatalf("insert book %d: %v", b.id, err)
		}
	}

	for _, v := range []struct {
		id, bookID, chapter, verse int64
		text                       string
	}{
		{1, 1, 1, 1, "Pada mulanya Allah menciptakan langit dan bumi."},
		{2, 1, 1, 2, "Bumi belum berbentuk dan kosong."},
		{3, 1, 1, 3, "Berfirmanlah Allah: \"Jadilah terang.\""},
		{4, 1, 2, 1, "Demikianlah diselesaikan langit dan bumi."},
		{5, 66, 22, 21, "Kasih karunia Tuhan Yesus menyertai kamu sekalian! Amin."},
	} {
		if _, err := db.ExecContext(context.Background(),
			"INSERT INTO verse (id, book_id, chapter, verse, text) VALUES (?, ?, ?, ?, ?)",
			v.id, v.bookID, v.chapter, v.verse, v.text); err != nil {
			t.Fatalf("insert verse %d: %v", v.id, err)
		}
	}

	return db, bibledb.New(db)
}

func TestBibleRepository_GetVerse(t *testing.T) {
	_, q := newBibleTestDB(t)
	repo := NewBibleRepository(q)

	v, err := repo.GetVerse(context.Background(), 1, 1, 1)
	if err != nil {
		t.Fatalf("GetVerse(1,1,1): %v", err)
	}
	if v.BookID != 1 || v.Chapter != 1 || v.Verse != 1 || v.Text != "Pada mulanya Allah menciptakan langit dan bumi." {
		t.Errorf("unexpected VerseInfo: %+v", v)
	}
}

func TestBibleRepository_GetVerse_NotFound(t *testing.T) {
	_, q := newBibleTestDB(t)
	repo := NewBibleRepository(q)

	_, err := repo.GetVerse(context.Background(), 999, 1, 1)
	if err == nil {
		t.Fatal("expected error for non-existent verse")
	}
}

func TestBibleRepository_GetVerseRange(t *testing.T) {
	_, q := newBibleTestDB(t)
	repo := NewBibleRepository(q)

	verses, err := repo.GetVerseRange(context.Background(), 1, 1, 1, 3)
	if err != nil {
		t.Fatalf("GetVerseRange(1,1,1,3): %v", err)
	}
	if len(verses) != 3 {
		t.Fatalf("expected 3 verses, got %d", len(verses))
	}
	if verses[0].Verse != 1 || verses[2].Verse != 3 {
		t.Errorf("unexpected range: first=%d last=%d", verses[0].Verse, verses[2].Verse)
	}
}

func TestBibleRepository_GetVerseRange_Empty(t *testing.T) {
	_, q := newBibleTestDB(t)
	repo := NewBibleRepository(q)

	verses, err := repo.GetVerseRange(context.Background(), 1, 99, 1, 5)
	if err != nil {
		t.Fatalf("GetVerseRange(1,99,1,5): %v", err)
	}
	if len(verses) != 0 {
		t.Errorf("expected 0 verses, got %d", len(verses))
	}
}

func TestBibleRepository_GetChapter(t *testing.T) {
	_, q := newBibleTestDB(t)
	repo := NewBibleRepository(q)

	verses, err := repo.GetChapter(context.Background(), 1, 1)
	if err != nil {
		t.Fatalf("GetChapter(1,1): %v", err)
	}
	if len(verses) != 3 {
		t.Fatalf("expected 3 verses in ch 1, got %d", len(verses))
	}
}

func TestBibleRepository_GetChapter_Empty(t *testing.T) {
	_, q := newBibleTestDB(t)
	repo := NewBibleRepository(q)

	verses, err := repo.GetChapter(context.Background(), 1, 99)
	if err != nil {
		t.Fatalf("GetChapter(1,99): %v", err)
	}
	if len(verses) != 0 {
		t.Errorf("expected 0 verses, got %d", len(verses))
	}
}

func TestBibleRepository_GetRandomVerse(t *testing.T) {
	_, q := newBibleTestDB(t)
	repo := NewBibleRepository(q)

	v, err := repo.GetRandomVerse(context.Background())
	if err != nil {
		t.Fatalf("GetRandomVerse: %v", err)
	}
	if v.BookID == 0 || v.Chapter == 0 || v.Text == "" {
		t.Errorf("unexpected random verse: %+v", v)
	}
}

func TestBibleRepository_GetBookByName(t *testing.T) {
	_, q := newBibleTestDB(t)
	repo := NewBibleRepository(q)

	b, err := repo.GetBookByName(context.Background(), "Kejadian")
	if err != nil {
		t.Fatalf("GetBookByName(Kejadian): %v", err)
	}
	if b.ID != 1 || b.Name != "Kejadian" {
		t.Errorf("unexpected BookInfo: %+v", b)
	}
}

func TestBibleRepository_GetBookByName_CaseInsensitive(t *testing.T) {
	_, q := newBibleTestDB(t)
	repo := NewBibleRepository(q)

	b, err := repo.GetBookByName(context.Background(), "kejadian")
	if err != nil {
		t.Fatalf("GetBookByName(kejadian): %v", err)
	}
	if b.ID != 1 {
		t.Errorf("expected book id 1, got %d", b.ID)
	}
}

func TestBibleRepository_GetBookByName_NotFound(t *testing.T) {
	_, q := newBibleTestDB(t)
	repo := NewBibleRepository(q)

	_, err := repo.GetBookByName(context.Background(), "TidakAda")
	if err == nil {
		t.Fatal("expected error for non-existent book")
	}
}

func TestBibleRepository_ListBooks(t *testing.T) {
	_, q := newBibleTestDB(t)
	repo := NewBibleRepository(q)

	books, err := repo.ListBooks(context.Background())
	if err != nil {
		t.Fatalf("ListBooks: %v", err)
	}
	if len(books) != 3 {
		t.Fatalf("expected 3 books, got %d", len(books))
	}
	if books[0].ID != 1 || books[0].Name != "Kejadian" {
		t.Errorf("first book: got %+v", books[0])
	}
}
