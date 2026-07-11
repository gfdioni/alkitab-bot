// Package config loads and provides application configuration from the environment.
//
// Configuration is loaded from a .env file (via godotenv) and OS environment
// variables. godotenv.Load() is best-effort — missing .env is not an error
// because production deployments may set real env vars directly. Only
// DISCORD_TOKEN is required; all other fields have safe defaults so the bot
// can start in a minimal configuration without every var being set.
package config

import (
	"log/slog"
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

// Config holds all application configuration values loaded from the environment.
type Config struct {
	// DiscordToken is the bot token used to authenticate with Discord's API.
	// This is the only required field — the bot cannot start without it.
	DiscordToken string

	// DefaultBible is the default Bible translation version (e.g. "TB").
	// Defaults to "TB" when unset.
	DefaultBible string

	// BotDatabase is the filesystem path to the bot's writable SQLite database
	// (used for user settings, book aliases, command stats, etc.).
	// Defaults to "data/bot.sqlite".
	BotDatabase string

	// BibleDirectory is the directory where Bible database files (*.sqlite)
	// are stored for automatic discovery.
	// Defaults to "assets/".
	BibleDirectory string

	// LogLevel controls the verbosity of application logging.
	// Accepted values follow slog conventions: "debug", "info", "warn", "error".
	// Defaults to "info".
	LogLevel string
}

// defaults
const (
	defaultBible    = "TB"
	defaultDatabase = "data/bot.sqlite"
	defaultBibleDir = "assets/"
	defaultLogLevel = "info"
)

// Load reads configuration from the environment. It calls godotenv.Load()
// first so a .env file can set variables, but treats a missing/unreadable
// .env file as non-fatal — production deployments often set env vars without
// a .env file. Returns an error only if the required DISCORD_TOKEN is empty.
func Load() (*Config, error) {
	if err := godotenv.Load(); err != nil {
		// godotenv.Load only fails when the file doesn't exist or can't be
		// read. Neither is fatal — env vars may come from the OS directly.
		slog.Debug("loading .env file", "error", err)
	}

	cfg := &Config{
		DiscordToken:   os.Getenv("DISCORD_TOKEN"),
		DefaultBible:   stringOrDefault(os.Getenv("DEFAULT_BIBLE"), defaultBible),
		BotDatabase:    stringOrDefault(os.Getenv("BOT_DATABASE"), defaultDatabase),
		BibleDirectory: stringOrDefault(os.Getenv("BIBLE_DIRECTORY"), defaultBibleDir),
		LogLevel:       stringOrDefault(os.Getenv("LOG_LEVEL"), defaultLogLevel),
	}

	if cfg.DiscordToken == "" {
		return nil, missingFieldError{Field: "DISCORD_TOKEN"}
	}

	return cfg, nil
}

// DiscoverBibleFiles searches dir for *.sqlite files and returns their paths.
// This is the automatic Bible database discovery mechanism — place .sqlite
// files in BIBLE_DIRECTORY and the bot finds them at startup.
// Returns an empty slice (not an error) when no files are found.
func DiscoverBibleFiles(dir string) ([]string, error) {
	pattern := filepath.Join(dir, "*.sqlite")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	return matches, nil
}

// stringOrDefault returns value if non-empty, otherwise fallback.
func stringOrDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// missingFieldError is returned when a required config field is empty.
type missingFieldError struct {
	Field string
}

func (e missingFieldError) Error() string {
	return "config: required field " + e.Field + " is not set"
}
