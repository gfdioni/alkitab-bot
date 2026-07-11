// Package service implements the business logic layer for BibleBot ID.
//
// Architecture:
//   - Service layer owns business logic: parsing resolution, caching, orchestration.
//   - Repository layer (internal/repository) is a thin data-access seam over sqlc.
//   - Parser layer (internal/parser) is pure text extraction with no side effects.
//   - Cache layer (internal/cache) is a transparent key-value store.
//
// Callers (Discord command handlers) use only the service layer — never
// repositories, parsers, or caches directly.
package service

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gfdioni/alkitab-bot/internal/config"
	"github.com/gfdioni/alkitab-bot/internal/database"
	"github.com/gfdioni/alkitab-bot/internal/repository"
)

// BibleVersion represents one installed Bible translation (TB, BIS, etc.).
type BibleVersion struct {
	Code      string                    // "TB", "BIS" — derived from filename (alkitab-tb.sqlite -> "TB")
	Name      string                    // human-readable from metadata table, fallback to Code
	Repo      repository.BibleRepository
	BookNames map[int64]string          // book_id -> canonical name, loaded once at startup
	FilePath  string                    // absolute path to the Bible .sqlite file
}

// BibleProvider manages multiple Bible versions and resolves which one to use.
//
// The interface exists so new Bible versions can be added at startup without
// refactoring the service layer — add a file to the Bible directory, restart,
// and the provider picks it up automatically.
type BibleProvider interface {
	// GetVersion returns the named version or an error if not found.
	GetVersion(code string) (BibleVersion, error)

	// DefaultVersion returns the configured default version.
	DefaultVersion() BibleVersion

	// ListVersions returns all installed versions.
	ListVersions() []BibleVersion
}

type bibleProvider struct {
	versions    map[string]BibleVersion
	defaultCode string
}

// NewBibleProvider creates a BibleProvider from the given versions.
// Returns an error if no versions are provided, or if defaultCode is not
// present in the versions map.
func NewBibleProvider(versions []BibleVersion, defaultCode string) (BibleProvider, error) {
	if len(versions) == 0 {
		return nil, fmt.Errorf("bible provider: at least one version required")
	}
	m := make(map[string]BibleVersion, len(versions))
	for _, v := range versions {
		m[v.Code] = v
	}
	if _, ok := m[defaultCode]; !ok {
		return nil, fmt.Errorf("bible provider: default version %q not in installed versions", defaultCode)
	}
	return &bibleProvider{versions: m, defaultCode: defaultCode}, nil
}

func (p *bibleProvider) GetVersion(code string) (BibleVersion, error) {
	v, ok := p.versions[code]
	if !ok {
		return BibleVersion{}, fmt.Errorf("bible version %q not found", code)
	}
	return v, nil
}

func (p *bibleProvider) DefaultVersion() BibleVersion {
	return p.versions[p.defaultCode]
}

func (p *bibleProvider) ListVersions() []BibleVersion {
	all := make([]BibleVersion, 0, len(p.versions))
	for _, v := range p.versions {
		all = append(all, v)
	}
	return all
}

// LoadBibleVersions discovers Bible SQLite files in bibleDir, opens each one,
// and returns a configured BibleProvider together with the opened *sql.DB
// handles (caller must close them on shutdown).
//
// Version code is derived from the filename: "alkitab-tb.sqlite" → "TB",
// "alkitab-bis.sqlite" → "BIS". The human-readable Name is read from the
// metadata table (key "name") if present, falling back to the version code.
func LoadBibleVersions(ctx context.Context, bibleDir string, defaultCode string) (BibleProvider, []*sql.DB, error) {
	files, err := config.DiscoverBibleFiles(bibleDir)
	if err != nil {
		return nil, nil, fmt.Errorf("discover bible files: %w", err)
	}
	if len(files) == 0 {
		return nil, nil, fmt.Errorf("no bible files found in %s", bibleDir)
	}

	versions := make([]BibleVersion, 0, len(files))
	dbs := make([]*sql.DB, 0, len(files))
	var closeAll []*sql.DB // track for cleanup on error

	for _, path := range files {
		db, queries, err := database.OpenBible(path)
		if err != nil {
			// Clean up already-opened databases on error.
			for _, c := range closeAll {
				c.Close()
			}
			return nil, nil, fmt.Errorf("open bible %s: %w", path, err)
		}
		closeAll = append(closeAll, db)

		code := versionCodeFromFilename(path)
		name := code

		// Attempt to read human-readable name from metadata, best-effort.
		meta, err := queries.GetMetadata(ctx, "name")
		if err == nil && meta.Value.Valid && meta.Value.String != "" {
			name = meta.Value.String
		}

		repo := repository.NewBibleRepository(queries)

		// Pre-load book names once — avoids per-request ListBooks() calls.
		books, err := repo.ListBooks(ctx)
		if err != nil {
			for _, c := range closeAll {
				c.Close()
			}
			return nil, nil, fmt.Errorf("list books for %s: %w", path, err)
		}
		bookNames := make(map[int64]string, len(books))
		for _, b := range books {
			bookNames[b.ID] = b.Name
		}

		versions = append(versions, BibleVersion{
			Code:      code,
			Name:      name,
			Repo:      repo,
			BookNames: bookNames,
			FilePath:  path,
		})
		dbs = append(dbs, db)
	}

	provider, err := NewBibleProvider(versions, defaultCode)
	if err != nil {
		for _, c := range closeAll {
			c.Close()
		}
		return nil, nil, fmt.Errorf("create bible provider: %w", err)
	}
	return provider, dbs, nil
}

// versionCodeFromFilename extracts the version code from a Bible filename.
// Example: "alkitab-tb.sqlite" → "TB", "/path/to/alkitab-bis.sqlite" → "BIS".
func versionCodeFromFilename(path string) string {
	base := filepath.Base(path)
	// Remove .sqlite extension.
	base = strings.TrimSuffix(base, ".sqlite")
	// Strip "alkitab-" prefix.
	base = strings.TrimPrefix(base, "alkitab-")
	return strings.ToUpper(base)
}
