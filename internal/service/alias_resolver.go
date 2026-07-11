package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/gfdioni/alkitab-bot/internal/repository"
)

// AliasResolver resolves raw book tokens (from the parser) to canonical
// book IDs by looking them up in an in-memory alias map loaded at startup.
//
// The parser never hardcodes aliases — all alias knowledge comes from the
// database, seeded externally. This keeps the parser a pure text-extraction
// layer without domain coupling.
type AliasResolver interface {
	// Resolve maps a raw book token (e.g. "Yoh", "Mzm", "1Kor") to a book ID
	// and canonical name. Returns false if the token is unknown.
	Resolve(token string) (bookID int64, canonicalName string, ok bool)
}

type aliasEntry struct {
	bookID        int64
	canonicalName string
}

type aliasResolver struct {
	aliases map[string]aliasEntry // normalized-lowercase token → entry
}

// NewAliasResolver loads all book aliases from the database and builds an
// in-memory lookup map. Canonical book names from ListBooks are also seeded
// as aliases, so a book's own name always resolves even without an explicit
// alias row.
//
// If the book_alias table is empty (fresh install), canonical names still
// provide basic lookup coverage.
func NewAliasResolver(ctx context.Context, botRepo repository.BotRepository, bibleRepo repository.BibleRepository) (AliasResolver, error) {
	// Pre-load all books for canonical name seeding.
	books, err := bibleRepo.ListBooks(ctx)
	if err != nil {
		return nil, fmt.Errorf("alias resolver: list books: %w", err)
	}
	canonical := make(map[int64]string, len(books))
	for _, b := range books {
		canonical[b.ID] = b.Name
	}

	// Build alias map seeded with canonical names.
	m := make(map[string]aliasEntry, len(books)+64)
	for id, name := range canonical {
		key := normalizeAlias(name)
		m[key] = aliasEntry{bookID: id, canonicalName: name}
	}

	// Load database aliases; they override canonical entries only if the
	// canonical name was not already present (same key, pre-seeded).
	aliases, err := botRepo.ListBookAliases(ctx)
	if err != nil {
		return nil, fmt.Errorf("alias resolver: list aliases: %w", err)
	}
	for _, a := range aliases {
		key := normalizeAlias(a.Alias)
		cn, ok := canonical[a.BookID]
		if !ok {
			cn = a.Alias // fallback if somehow book ID isn't in canonical list
		}
		m[key] = aliasEntry{bookID: a.BookID, canonicalName: cn}
	}

	return &aliasResolver{aliases: m}, nil
}

func (r *aliasResolver) Resolve(token string) (bookID int64, canonicalName string, ok bool) {
	entry, found := r.aliases[normalizeAlias(token)]
	if !found {
		return 0, "", false
	}
	return entry.bookID, entry.canonicalName, true
}

// normalizeAlias lowercases and trims whitespace for case-insensitive lookup.
func normalizeAlias(s string) string {
	return strings.TrimSpace(strings.ToLower(s))
}
