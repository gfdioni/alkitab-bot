package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/gfdioni/alkitab-bot/internal/repository"
)

// EnsureFTSIndex checks the SHA-256 fingerprint of the Bible file against the
// stored fingerprint in bot.sqlite. If they match, the FTS index is current
// and the rebuild is skipped. Otherwise, it rebuilds the index from scratch
// and persists the new fingerprint.
//
// Idempotent: atomically deletes existing rows for the version then
// bulk-inserts all verses in a single transaction, so re-runs on restart
// do not duplicate entries and do not leave a partial index on crash.
func EnsureFTSIndex(ctx context.Context, botRepo repository.BotRepository, bibleRepo repository.BibleRepository, versionCode string, bibleFilePath string, logger *slog.Logger) error {
	// 1. Compute SHA-256 fingerprint of the Bible file.
	fingerprint, err := computeFingerprint(bibleFilePath)
	if err != nil {
		return fmt.Errorf("fts indexer: compute fingerprint for %s: %w", versionCode, err)
	}

	// 2. Check stored fingerprint.
	stored, err := botRepo.GetFTSFingerprint(ctx, versionCode)
	if err == nil && stored == fingerprint {
		logger.InfoContext(ctx, "fts index current, skipping rebuild",
			"version", versionCode,
		)
		return nil
	}
	// If err is sql.ErrNoRows, that's expected on first run — proceed to build.
	// If err is something else, return it.
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("fts indexer: get fingerprint for %s: %w", versionCode, err)
	}

	// 3. Rebuild — read all verses from the Bible DB.
	// ponytail: ListAllVerses loads all ~31k verses into memory at once.
	// For the current dataset this is well under 10MB; streaming would be
	// over-engineering. Revisit if a future Bible version exceeds ~200k verses.
	verses, err := bibleRepo.ListAllVerses(ctx)
	if err != nil {
		return fmt.Errorf("fts indexer: list all verses for %s: %w", versionCode, err)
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

	if err := botRepo.ReplaceFTSForVersion(ctx, versionCode, ftsVerses); err != nil {
		return fmt.Errorf("fts indexer: replace for %s: %w", versionCode, err)
	}

	// 4. Persist new fingerprint.
	if err := botRepo.SetFTSFingerprint(ctx, versionCode, fingerprint, bibleFilePath); err != nil {
		return fmt.Errorf("fts indexer: persist fingerprint for %s: %w", versionCode, err)
	}

	logger.InfoContext(ctx, "fts index built",
		"version", versionCode,
		"verses", len(ftsVerses),
	)
	return nil
}

// computeFingerprint returns the hex-encoded SHA-256 hash of the file at path.
func computeFingerprint(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open file: %w", err)
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("hash file: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
