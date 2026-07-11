package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DISCORD_TOKEN", "test-token")
	// Deliberately not setting DEFAULT_BIBLE, BOT_DATABASE, BIBLE_DIRECTORY, LOG_LEVEL

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if cfg.DiscordToken != "test-token" {
		t.Errorf("DiscordToken = %q, want %q", cfg.DiscordToken, "test-token")
	}
	if cfg.DefaultBible != defaultBible {
		t.Errorf("DefaultBible = %q, want %q", cfg.DefaultBible, defaultBible)
	}
	if cfg.BotDatabase != defaultDatabase {
		t.Errorf("BotDatabase = %q, want %q", cfg.BotDatabase, defaultDatabase)
	}
	if cfg.BibleDirectory != defaultBibleDir {
		t.Errorf("BibleDirectory = %q, want %q", cfg.BibleDirectory, defaultBibleDir)
	}
	if cfg.LogLevel != defaultLogLevel {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, defaultLogLevel)
	}
}

func TestLoadExplicitValues(t *testing.T) {
	t.Setenv("DISCORD_TOKEN", "my-token")
	t.Setenv("DEFAULT_BIBLE", "BIS")
	t.Setenv("BOT_DATABASE", "/custom/path/bot.db")
	t.Setenv("BIBLE_DIRECTORY", "/custom/bibles/")
	t.Setenv("LOG_LEVEL", "debug")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if cfg.DiscordToken != "my-token" {
		t.Errorf("DiscordToken = %q, want %q", cfg.DiscordToken, "my-token")
	}
	if cfg.DefaultBible != "BIS" {
		t.Errorf("DefaultBible = %q, want %q", cfg.DefaultBible, "BIS")
	}
	if cfg.BotDatabase != "/custom/path/bot.db" {
		t.Errorf("BotDatabase = %q, want %q", cfg.BotDatabase, "/custom/path/bot.db")
	}
	if cfg.BibleDirectory != "/custom/bibles/" {
		t.Errorf("BibleDirectory = %q, want %q", cfg.BibleDirectory, "/custom/bibles/")
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, "debug")
	}
}

func TestLoadMissingToken(t *testing.T) {
	// Ensure DISCORD_TOKEN is not set
	t.Setenv("DISCORD_TOKEN", "")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() expected error for missing DISCORD_TOKEN, got nil")
	}
}

func TestDiscoverBibleFiles(t *testing.T) {
	dir := t.TempDir()

	// Create a couple of fake Bible database files
	files := []string{"tb.sqlite", "bis.sqlite"}
	for _, f := range files {
		path := filepath.Join(dir, f)
		if err := os.WriteFile(path, []byte("fake sqlite content"), 0o644); err != nil {
			t.Fatalf("failed to create test file %s: %v", path, err)
		}
	}

	// Create a non-.sqlite file that should NOT be matched
	if err := os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("not a db"), 0o644); err != nil {
		t.Fatalf("failed to create readme.txt: %v", err)
	}

	got, err := DiscoverBibleFiles(dir)
	if err != nil {
		t.Fatalf("DiscoverBibleFiles() unexpected error: %v", err)
	}

	if len(got) != len(files) {
		t.Fatalf("DiscoverBibleFiles() returned %d files, want %d: %v", len(got), len(files), got)
	}

	// Check all expected files are present in results
	expected := make(map[string]bool)
	for _, f := range files {
		expected[filepath.Join(dir, f)] = true
	}
	for _, p := range got {
		if !expected[p] {
			t.Errorf("DiscoverBibleFiles() returned unexpected path: %s", p)
		}
	}
}

func TestDiscoverBibleFilesEmptyDir(t *testing.T) {
	dir := t.TempDir()

	got, err := DiscoverBibleFiles(dir)
	if err != nil {
		t.Fatalf("DiscoverBibleFiles() unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("DiscoverBibleFiles() returned %d files, want 0: %v", len(got), got)
	}
}

func TestDiscoverBibleFilesNonExistentDir(t *testing.T) {
	// filepath.Glob does not error on non-existent directories — it returns
	// an empty slice. Verify this behaviour.
	dir := filepath.Join(t.TempDir(), "does-not-exist")

	got, err := DiscoverBibleFiles(dir)
	if err != nil {
		t.Fatalf("DiscoverBibleFiles() unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("DiscoverBibleFiles() returned %d files, want 0: %v", len(got), got)
	}
}
