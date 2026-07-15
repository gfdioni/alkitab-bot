package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"github.com/gfdioni/alkitab-bot/internal/database/botdb"
)

// AliasInfo is a cleaned book alias entry (no sqlc types exposed).
type AliasInfo struct {
	BookID int64
	Alias  string
}

// SearchResult is one FTS5 match result with parsed numeric fields.
// BookID/Chapter/Verse are parsed from FTS5 string columns.
type SearchResult struct {
	BookID  int64
	Chapter int
	Verse   int
	Text    string
	Rank    float64
}

// FTSVerse is one verse's data for FTS index population.
type FTSVerse struct {
	BookID  int64
	Chapter int
	Verse   int
	Text    string
}

// BotRepository provides access to bot-owned data: aliases, guild settings,
// search history, usage stats, and FTS5 verse search.
//
// No business logic lives here — this layer converts types and wraps errors.
// The service layer decides what results mean and how to handle "not found".
type BotRepository interface {
	// ListBookAliases returns all book aliases ordered by priority descending,
	// then alias ascending. Typically loaded at startup.
	ListBookAliases(ctx context.Context) ([]AliasInfo, error)

	// SearchVerses runs FTS5 full-text search against verse_fts.
	// Returns up to limit results ordered by relevance (rank).
	SearchVerses(ctx context.Context, bibleVersion, query string, limit int) ([]SearchResult, error)

	// GetGuildDefaultBible returns guild's configured default Bible version.
	// Returns "" + error (sql.ErrNoRows) if no setting exists; caller decides fallback.
	GetGuildDefaultBible(ctx context.Context, guildID string) (string, error)

	// SetGuildDefaultBible upserts the guild's default Bible version setting.
	SetGuildDefaultBible(ctx context.Context, guildID, bible string) error

	// GetGuildAutoVerse returns whether automatic verse-reply detection is
	// enabled for the guild. Returns true (the default) if no setting row
	// exists yet — sql.ErrNoRows is treated as "not configured, use default"
	// rather than propagated, since auto-verse defaults to enabled.
	GetGuildAutoVerse(ctx context.Context, guildID string) (bool, error)

	// SetGuildAutoVerse upserts the guild's auto-verse-reply toggle.
	SetGuildAutoVerse(ctx context.Context, guildID string, enabled bool) error

	// RecordSearchHistory logs a search query for a guild/user.
	RecordSearchHistory(ctx context.Context, guildID, userID, query string) error

	// RecordUsageStat logs a command usage for a guild/user.
	RecordUsageStat(ctx context.Context, guildID, userID, command string) error

	// DeleteFTSVersion removes all FTS entries for the given Bible version.
	// Called at startup before rebuilding the index to avoid duplicates.
	DeleteFTSVersion(ctx context.Context, bibleVersion string) error

	// InsertFTSVerse inserts a single verse into the FTS index.
	// bookID/chapter/verse are strings because FTS5 stores them as text.
	InsertFTSVerse(ctx context.Context, bibleVersion, bookID, chapter, verse, text string) error

	// CountFTSVersesForVersion returns the number of FTS entries for a version.
	CountFTSVersesForVersion(ctx context.Context, bibleVersion string) (int64, error)

	// ReplaceFTSForVersion atomically replaces the FTS index for one Bible
	// version: deletes existing rows then bulk-inserts all verses in a single
	// transaction. Called once per version at startup. The transaction avoids
	// 31k individual auto-commits (~30x faster than per-row InsertFTSVerse).
	ReplaceFTSForVersion(ctx context.Context, bibleVersion string, verses []FTSVerse) error

	// GetFTSFingerprint returns the stored SHA-256 fingerprint for a Bible
	// version's FTS index. Returns sql.ErrNoRows (wrapped) if no fingerprint
	// exists yet.
	GetFTSFingerprint(ctx context.Context, bibleVersion string) (string, error)

	// SetFTSFingerprint stores or replaces the fingerprint after an FTS rebuild.
	SetFTSFingerprint(ctx context.Context, bibleVersion, fingerprint, filePath string) error
}

type botRepository struct {
	db *sql.DB
	q  *botdb.Queries
}

// NewBotRepository creates a BotRepository backed by the given database
// connection and sqlc queries. The *sql.DB is needed for transactional
// bulk operations (FTS index rebuild); individual queries go through q.
func NewBotRepository(db *sql.DB, q *botdb.Queries) BotRepository {
	return &botRepository{db: db, q: q}
}

func (r *botRepository) ListBookAliases(ctx context.Context) ([]AliasInfo, error) {
	rows, err := r.q.ListBookAliases(ctx)
	if err != nil {
		return nil, fmt.Errorf("list book aliases: %w", err)
	}
	result := make([]AliasInfo, len(rows))
	for i, a := range rows {
		result[i] = AliasInfo{
			BookID: a.BookID,
			Alias:  a.Alias,
		}
	}
	return result, nil
}

func (r *botRepository) SearchVerses(ctx context.Context, bibleVersion, query string, limit int) ([]SearchResult, error) {
	rows, err := r.q.SearchVerses(ctx, bibleVersion, query, int64(limit))
	if err != nil {
		return nil, fmt.Errorf("search verses %q (version=%s): %w", query, bibleVersion, err)
	}
	result := make([]SearchResult, len(rows))
	for i, row := range rows {
		bookID, err := strconv.ParseInt(row.BookID, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("search result: parse book_id %q: %w", row.BookID, err)
		}
		chapter, err := strconv.Atoi(row.Chapter)
		if err != nil {
			return nil, fmt.Errorf("search result: parse chapter %q: %w", row.Chapter, err)
		}
		verse, err := strconv.Atoi(row.Verse)
		if err != nil {
			return nil, fmt.Errorf("search result: parse verse %q: %w", row.Verse, err)
		}
		result[i] = SearchResult{
			BookID:  bookID,
			Chapter: chapter,
			Verse:   verse,
			Text:    row.Text,
			Rank:    row.Rank,
		}
	}
	return result, nil
}

func (r *botRepository) GetGuildDefaultBible(ctx context.Context, guildID string) (string, error) {
	s, err := r.q.GetGuildSetting(ctx, guildID)
	if err != nil {
		return "", fmt.Errorf("get guild setting %s: %w", guildID, err)
	}
	return s.DefaultBible, nil
}

func (r *botRepository) SetGuildDefaultBible(ctx context.Context, guildID, bible string) error {
	err := r.q.UpsertGuildSetting(ctx, botdb.UpsertGuildSettingParams{
		GuildID:      guildID,
		DefaultBible: bible,
	})
	if err != nil {
		return fmt.Errorf("set guild default bible %s: %w", guildID, err)
	}
	return nil
}

func (r *botRepository) GetGuildAutoVerse(ctx context.Context, guildID string) (bool, error) {
	s, err := r.q.GetGuildSetting(ctx, guildID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return true, nil // no row yet — default is enabled
		}
		return false, fmt.Errorf("get guild auto verse %s: %w", guildID, err)
	}
	return s.AutoVerseEnabled != 0, nil
}

func (r *botRepository) SetGuildAutoVerse(ctx context.Context, guildID string, enabled bool) error {
	var v int64
	if enabled {
		v = 1
	}
	err := r.q.UpsertGuildAutoVerse(ctx, botdb.UpsertGuildAutoVerseParams{
		GuildID:          guildID,
		AutoVerseEnabled: v,
	})
	if err != nil {
		return fmt.Errorf("set guild auto verse %s: %w", guildID, err)
	}
	return nil
}

func (r *botRepository) RecordSearchHistory(ctx context.Context, guildID, userID, query string) error {
	err := r.q.InsertSearchHistory(ctx, botdb.InsertSearchHistoryParams{
		GuildID: sql.NullString{String: guildID, Valid: guildID != ""},
		UserID:  userID,
		Query:   query,
	})
	if err != nil {
		return fmt.Errorf("record search history: %w", err)
	}
	return nil
}

func (r *botRepository) RecordUsageStat(ctx context.Context, guildID, userID, command string) error {
	err := r.q.InsertUsageStat(ctx, botdb.InsertUsageStatParams{
		GuildID: sql.NullString{String: guildID, Valid: guildID != ""},
		UserID:  userID,
		Command: command,
	})
	if err != nil {
		return fmt.Errorf("record usage stat: %w", err)
	}
	return nil
}

func (r *botRepository) DeleteFTSVersion(ctx context.Context, bibleVersion string) error {
	if err := r.q.DeleteFTSVersion(ctx, bibleVersion); err != nil {
		return fmt.Errorf("delete fts version %s: %w", bibleVersion, err)
	}
	return nil
}

func (r *botRepository) InsertFTSVerse(ctx context.Context, bibleVersion, bookID, chapter, verse, text string) error {
	if err := r.q.InsertFTSVerse(ctx, botdb.InsertFTSVerseParams{
		BibleVersion: bibleVersion,
		BookID:       bookID,
		Chapter:      chapter,
		Verse:        verse,
		Text:         text,
	}); err != nil {
		return fmt.Errorf("insert fts verse: %w", err)
	}
	return nil
}

func (r *botRepository) CountFTSVersesForVersion(ctx context.Context, bibleVersion string) (int64, error) {
	n, err := r.q.CountFTSVersesForVersion(ctx, bibleVersion)
	if err != nil {
		return 0, fmt.Errorf("count fts verses for %s: %w", bibleVersion, err)
	}
	return n, nil
}

func (r *botRepository) GetFTSFingerprint(ctx context.Context, bibleVersion string) (string, error) {
	fp, err := r.q.GetFTSFingerprint(ctx, bibleVersion)
	if err != nil {
		return "", fmt.Errorf("get fts fingerprint for %s: %w", bibleVersion, err)
	}
	return fp.Fingerprint, nil
}

func (r *botRepository) SetFTSFingerprint(ctx context.Context, bibleVersion, fingerprint, filePath string) error {
	err := r.q.UpsertFTSFingerprint(ctx, botdb.UpsertFTSFingerprintParams{
		BibleVersion: bibleVersion,
		Fingerprint:  fingerprint,
		FilePath:     filePath,
	})
	if err != nil {
		return fmt.Errorf("set fts fingerprint for %s: %w", bibleVersion, err)
	}
	return nil
}

func (r *botRepository) ReplaceFTSForVersion(ctx context.Context, bibleVersion string, verses []FTSVerse) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("replace fts %s: begin tx: %w", bibleVersion, err)
	}
	defer func() {
		if err != nil {
			tx.Rollback()
		}
	}()

	txQ := r.q.WithTx(tx)

	if err := txQ.DeleteFTSVersion(ctx, bibleVersion); err != nil {
		return fmt.Errorf("replace fts %s: delete: %w", bibleVersion, err)
	}

	for _, v := range verses {
		ftsv := FTSVerse(v)
		if err := txQ.InsertFTSVerse(ctx, botdb.InsertFTSVerseParams{
			BibleVersion: bibleVersion,
			BookID:       strconv.FormatInt(ftsv.BookID, 10),
			Chapter:      strconv.Itoa(ftsv.Chapter),
			Verse:        strconv.Itoa(ftsv.Verse),
			Text:         ftsv.Text,
		}); err != nil {
			return fmt.Errorf("replace fts %s: insert verse: %w", bibleVersion, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("replace fts %s: commit: %w", bibleVersion, err)
	}
	return nil
}
