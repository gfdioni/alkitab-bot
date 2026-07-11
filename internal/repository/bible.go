// Package repository provides domain-oriented interfaces over generated sqlc code.
//
// This is a thin translation layer only — it converts sqlc's sql.NullXxx types
// to clean Go types and wraps errors with context. Zero business logic lives
// here. The service layer (internal/service), not repository, decides what
// lookups mean and how to present results (including "not found") to callers.
package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/gfdioni/alkitab-bot/internal/database/bibledb"
)

// BookInfo is a clean domain struct for a Bible book.
// All fields are plain Go types — no sql.NullXxx leaks past the repository seam.
type BookInfo struct {
	ID   int64
	Name string
}

// VerseInfo is a clean domain struct for a single Bible verse.
// Chapter and Verse are int (not int64) for ergonomic formatting downstream.
type VerseInfo struct {
	BookID  int64
	Chapter int
	Verse   int
	Text    string
}

// BibleRepository provides read-only access to Bible content (verses, books).
//
// Every method wraps the corresponding sqlc-generated query, converting
// parameters from plain Go types to sql.NullXxx and results back. "Not found"
// errors (sql.ErrNoRows) propagate to the caller with context — the service
// layer decides what "not found" means for each use case.
type BibleRepository interface {
	// GetVerse looks up a single verse by book, chapter, and verse number.
	GetVerse(ctx context.Context, bookID int64, chapter, verse int) (VerseInfo, error)

	// GetVerseRange returns an inclusive range of verses within a chapter.
	GetVerseRange(ctx context.Context, bookID int64, chapter, verseStart, verseEnd int) ([]VerseInfo, error)

	// GetChapter returns all verses in a chapter, ordered by verse number.
	GetChapter(ctx context.Context, bookID int64, chapter int) ([]VerseInfo, error)

	// GetRandomVerse returns a random verse from the entire Bible.
	GetRandomVerse(ctx context.Context) (VerseInfo, error)

	// GetBookByName looks up a book by its canonical name (case-insensitive).
	// Returns sql.ErrNoRows wrapped in context if no match.
	GetBookByName(ctx context.Context, name string) (BookInfo, error)

	// ListBooks returns all books ordered by ID.
	ListBooks(ctx context.Context) ([]BookInfo, error)

	// ListAllVerses returns every verse in the Bible, ordered by
	// book_id, chapter, verse. Used at startup to populate the FTS index.
	ListAllVerses(ctx context.Context) ([]VerseInfo, error)
}

type bibleRepository struct {
	q *bibledb.Queries
}

// NewBibleRepository creates a BibleRepository backed by the given sqlc queries.
func NewBibleRepository(q *bibledb.Queries) BibleRepository {
	return &bibleRepository{q: q}
}

func verseToInfo(v bibledb.Verse) VerseInfo {
	// ponytail: All fields in a valid Bible file are non-null, but we
	// defensively zero-value nil fields rather than panic. The service layer
	// never sees sql.NullXxx types.
	return VerseInfo{
		BookID:  v.BookID.Int64,
		Chapter: int(v.Chapter.Int64),
		Verse:   int(v.Verse.Int64),
		Text:    v.Text.String,
	}
}

func bookToInfo(b bibledb.Book) BookInfo {
	return BookInfo{
		ID:   b.ID,
		Name: b.Name.String,
	}
}

func (r *bibleRepository) GetVerse(ctx context.Context, bookID int64, chapter, verse int) (VerseInfo, error) {
	v, err := r.q.GetVerse(ctx, bibledb.GetVerseParams{
		BookID:  sql.NullInt64{Int64: bookID, Valid: true},
		Chapter: sql.NullInt64{Int64: int64(chapter), Valid: true},
		Verse:   sql.NullInt64{Int64: int64(verse), Valid: true},
	})
	if err != nil {
		return VerseInfo{}, fmt.Errorf("get verse book=%d ch=%d v=%d: %w", bookID, chapter, verse, err)
	}
	return verseToInfo(v), nil
}

func (r *bibleRepository) GetVerseRange(ctx context.Context, bookID int64, chapter, verseStart, verseEnd int) ([]VerseInfo, error) {
	rows, err := r.q.GetVerseRange(ctx, bibledb.GetVerseRangeParams{
		TargetBookID:  sql.NullInt64{Int64: bookID, Valid: true},
		TargetChapter: sql.NullInt64{Int64: int64(chapter), Valid: true},
		VerseStart:    sql.NullInt64{Int64: int64(verseStart), Valid: true},
		VerseEnd:      sql.NullInt64{Int64: int64(verseEnd), Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("get verse range book=%d ch=%d v=%d-%d: %w", bookID, chapter, verseStart, verseEnd, err)
	}
	result := make([]VerseInfo, len(rows))
	for i, v := range rows {
		result[i] = verseToInfo(v)
	}
	return result, nil
}

func (r *bibleRepository) GetChapter(ctx context.Context, bookID int64, chapter int) ([]VerseInfo, error) {
	rows, err := r.q.GetChapter(ctx, bibledb.GetChapterParams{
		BookID:  sql.NullInt64{Int64: bookID, Valid: true},
		Chapter: sql.NullInt64{Int64: int64(chapter), Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("get chapter book=%d ch=%d: %w", bookID, chapter, err)
	}
	result := make([]VerseInfo, len(rows))
	for i, v := range rows {
		result[i] = verseToInfo(v)
	}
	return result, nil
}

func (r *bibleRepository) GetRandomVerse(ctx context.Context) (VerseInfo, error) {
	v, err := r.q.GetRandomVerse(ctx)
	if err != nil {
		return VerseInfo{}, fmt.Errorf("get random verse: %w", err)
	}
	return verseToInfo(v), nil
}

func (r *bibleRepository) GetBookByName(ctx context.Context, name string) (BookInfo, error) {
	b, err := r.q.GetBookByNameNoCase(ctx, sql.NullString{String: name, Valid: true})
	if err != nil {
		return BookInfo{}, fmt.Errorf("get book by name %q: %w", name, err)
	}
	return bookToInfo(b), nil
}

func (r *bibleRepository) ListBooks(ctx context.Context) ([]BookInfo, error) {
	rows, err := r.q.ListBooks(ctx)
	if err != nil {
		return nil, fmt.Errorf("list books: %w", err)
	}
	result := make([]BookInfo, len(rows))
	for i, b := range rows {
		result[i] = bookToInfo(b)
	}
	return result, nil
}

func (r *bibleRepository) ListAllVerses(ctx context.Context) ([]VerseInfo, error) {
	rows, err := r.q.ListAllVerses(ctx)
	if err != nil {
		return nil, fmt.Errorf("list all verses: %w", err)
	}
	result := make([]VerseInfo, len(rows))
	for i, v := range rows {
		result[i] = verseToInfo(v)
	}
	return result, nil
}
