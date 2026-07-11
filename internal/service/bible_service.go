package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/gfdioni/alkitab-bot/internal/cache"
	"github.com/gfdioni/alkitab-bot/internal/parser"
	"github.com/gfdioni/alkitab-bot/internal/repository"
)

var (
	ErrVerseNotFound    = errors.New("verse not found")
	ErrUnknownBook      = errors.New("unknown book")
	ErrInvalidReference = errors.New("invalid reference")
)

// LookupResult is the structured result of a verse lookup, ready for
// rendering by the Discord embed layer.
type LookupResult struct {
	BookName   string
	Chapter    int
	VerseStart int  // 0 if whole chapter
	VerseEnd   int
	IsRange    bool
	IsChapter  bool
	Verses     []repository.VerseInfo
	Version    string
}

// BibleService is the core business logic layer. It orchestrates parsing,
// alias resolution, verse lookup, and caching. Discord command handlers
// call only this service — never the repository, parser, or cache directly.
type BibleService struct {
	provider BibleProvider
	resolver AliasResolver
	cache    cache.Cache
	botRepo  repository.BotRepository
	logger   *slog.Logger
}

// NewBibleService creates a BibleService with the given dependencies.
func NewBibleService(
	provider BibleProvider,
	resolver AliasResolver,
	botRepo repository.BotRepository,
	cache cache.Cache,
	logger *slog.Logger,
) *BibleService {
	return &BibleService{
		provider: provider,
		resolver: resolver,
		cache:    cache,
		botRepo:  botRepo,
		logger:   logger,
	}
}

// LookupVerse resolves a reference string (e.g. "Yoh 3:16" or "Mazmur 23")
// against the given Bible version, returning formatted verse(s).
//
// It handles single verse, verse range, and whole chapter lookups based on
// the parsed Reference fields.
func (s *BibleService) LookupVerse(ctx context.Context, versionCode string, refStr string) (LookupResult, error) {
	// Cache check — normalize key so "Yoh 3:16" and "Yoh  3:16" hit same slot.
	normalized := strings.ToLower(strings.Join(strings.Fields(refStr), " "))
	cacheKey := "lookup:" + versionCode + ":" + normalized
	if cached, ok := s.cache.Get(cacheKey); ok {
		if result, ok2 := cached.(LookupResult); ok2 {
			return result, nil
		}
	}

	// Parse reference string.
	ref, err := parser.Parse(refStr)
	if err != nil {
		return LookupResult{}, fmt.Errorf("%w: %s", ErrInvalidReference, err)
	}

	// Resolve book alias.
	bookID, canonicalName, ok := s.resolver.Resolve(ref.Book)
	if !ok {
		return LookupResult{}, fmt.Errorf("%w: %s", ErrUnknownBook, ref.Book)
	}

	// Get Bible version.
	version, err := s.provider.GetVersion(versionCode)
	if err != nil {
		return LookupResult{}, fmt.Errorf("get version: %w", err)
	}

	// Branch on Reference fields.
	result := LookupResult{
		BookName: canonicalName,
		Chapter:  ref.Chapter,
		Version:  version.Code,
	}

	switch {
	case ref.IsRange:
		verses, err := version.Repo.GetVerseRange(ctx, bookID, ref.Chapter, ref.VerseStart, ref.VerseEnd)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return LookupResult{}, ErrVerseNotFound
			}
			return LookupResult{}, fmt.Errorf("get verse range %s %d:%d-%d: %w", canonicalName, ref.Chapter, ref.VerseStart, ref.VerseEnd, err)
		}
		result.VerseStart = ref.VerseStart
		result.VerseEnd = ref.VerseEnd
		result.IsRange = true
		result.Verses = verses

	case ref.VerseStart > 0 && !ref.IsRange:
		verse, err := version.Repo.GetVerse(ctx, bookID, ref.Chapter, ref.VerseStart)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return LookupResult{}, ErrVerseNotFound
			}
			return LookupResult{}, fmt.Errorf("get verse %s %d:%d: %w", canonicalName, ref.Chapter, ref.VerseStart, err)
		}
		result.VerseStart = ref.VerseStart
		result.VerseEnd = ref.VerseStart
		result.Verses = []repository.VerseInfo{verse}

	default:
		// Whole chapter (VerseStart == 0, no range).
		verses, err := version.Repo.GetChapter(ctx, bookID, ref.Chapter)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return LookupResult{}, ErrVerseNotFound
			}
			return LookupResult{}, fmt.Errorf("get chapter %s %d: %w", canonicalName, ref.Chapter, err)
		}
		result.IsChapter = true
		result.Verses = verses
	}

	s.cache.Set(cacheKey, result)
	return result, nil
}

// Search runs an FTS5 full-text query and returns matching verses.
func (s *BibleService) Search(ctx context.Context, versionCode string, query string, limit int) ([]repository.SearchResult, error) {
	if limit <= 0 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}

	results, err := s.botRepo.SearchVerses(ctx, versionCode, query, limit)
	if err != nil {
		return nil, fmt.Errorf("search %q (version=%s): %w", query, versionCode, err)
	}
	return results, nil
}

// RandomVerse returns a random verse from the specified Bible version.
func (s *BibleService) RandomVerse(ctx context.Context, versionCode string) (LookupResult, error) {
	version, err := s.provider.GetVersion(versionCode)
	if err != nil {
		return LookupResult{}, fmt.Errorf("random verse: get version: %w", err)
	}

	verse, err := version.Repo.GetRandomVerse(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return LookupResult{}, ErrVerseNotFound
		}
		return LookupResult{}, fmt.Errorf("random verse: %w", err)
	}

	bookName := version.BookNames[verse.BookID]
	if bookName == "" {
		bookName = fmt.Sprintf("Book(%d)", verse.BookID)
	}

	return LookupResult{
		BookName:   bookName,
		Chapter:    verse.Chapter,
		VerseStart: verse.Verse,
		VerseEnd:   verse.Verse,
		Verses:     []repository.VerseInfo{verse},
		Version:    version.Code,
	}, nil
}

// FormatVerses concatenates verse texts into a single string with verse
// number prefixes. Used for Discord embed content or plain-text fallback.
// Verses are expected to be in order.
func FormatVerses(verses []repository.VerseInfo, isChapter bool) string {
	if len(verses) == 0 {
		return ""
	}
	var sb strings.Builder
	for i, v := range verses {
		if i > 0 {
			sb.WriteString(" ")
		}
		if isChapter {
			sb.WriteString(fmt.Sprintf("**%d.** ", v.Verse))
		} else {
			sb.WriteString(fmt.Sprintf("(%d) ", v.Verse))
		}
		sb.WriteString(v.Text)
	}
	return sb.String()
}
