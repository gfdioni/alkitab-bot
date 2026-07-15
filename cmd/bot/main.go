// Package main is the entry point for BibleBot ID — a Discord bot for
// Indonesian Bible verse lookups.
//
// Startup sequence:
//  1. Load configuration from environment (discord token required).
//  2. Set up structured logging (slog) at the configured level.
//  3. Open the bot database (bot.sqlite), applying schema if needed.
//  4. Seed book aliases (idempotent — safe every run).
//  5. Discover and open all Bible databases from the configured directory.
//  6. Create repository layer (bot repo, Bible repos inside each version).
//  7. Build the alias resolver (loads aliases + canonical names into memory).
//  8. Create the LRU verse cache (10 000 entries).
//  9. Create the Bible service (orchestrates parse → resolve → lookup).
// 10. Populate the FTS search index for every installed Bible version.
// 11. Create and start the Discord bot.
// 12. Wait for SIGINT/SIGTERM, cancel context, then shut down gracefully.
//
// All startup steps are logged at info level. Fatal errors exit(1).
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gfdioni/alkitab-bot/internal/cache"
	"github.com/gfdioni/alkitab-bot/internal/config"
	"github.com/gfdioni/alkitab-bot/internal/database"
	"github.com/gfdioni/alkitab-bot/internal/discord"
	"github.com/gfdioni/alkitab-bot/internal/repository"
	"github.com/gfdioni/alkitab-bot/internal/service"
)

func main() {
	// 1. Load configuration.
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	// 2. Set up structured logger.
	logLevel := new(slog.LevelVar)
	logLevel.UnmarshalText([]byte(cfg.LogLevel)) //nolint:errcheck — validated by slog
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: logLevel,
	}))
	slog.SetDefault(logger)

	logger.Info("starting alkitab-bot",
		slog.String("default_bible", cfg.DefaultBible),
		slog.String("bible_directory", cfg.BibleDirectory),
		slog.String("bot_database", cfg.BotDatabase),
	)

	// 3. Open bot database.
	ctx := context.Background()
	botDB, botQueries, err := database.OpenBot(ctx, cfg.BotDatabase)
	if err != nil {
		logger.Error("failed to open bot database", "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := botDB.Close(); err != nil {
			logger.Error("closing bot database", "error", err)
		}
	}()
	logger.Info("bot database opened")

	// 4. Seed book aliases (idempotent).
	if err := database.SeedBookAliases(ctx, botQueries); err != nil {
		logger.Error("failed to seed book aliases", "error", err)
		os.Exit(1)
	}
	logger.Info("book aliases seeded")

	// 5. Discover and open all Bible databases.
	provider, bibleDBs, err := service.LoadBibleVersions(ctx, cfg.BibleDirectory, cfg.DefaultBible)
	if err != nil {
		logger.Error("failed to load bible versions", "error", err)
		os.Exit(1)
	}
	defer func() {
		for _, db := range bibleDBs {
			if err := db.Close(); err != nil {
				logger.Error("closing bible database", "error", err)
			}
		}
	}()
	versions := provider.ListVersions()
	logger.Info("bible versions loaded", slog.Int("count", len(versions)))
	for _, v := range versions {
		logger.Info("bible version available", slog.String("code", v.Code), slog.String("name", v.Name))
	}

	// 6. Create bot repository.
	botRepo := repository.NewBotRepository(botDB, botQueries)

	// 7. Build alias resolver (needs a Bible repository — use default version).
	aliasResolver, err := service.NewAliasResolver(ctx, botRepo, provider.DefaultVersion().Repo)
	if err != nil {
		logger.Error("failed to create alias resolver", "error", err)
		os.Exit(1)
	}
	logger.Info("alias resolver built")

	// 8. Create LRU cache.
	verseCache, err := cache.NewLRUCache(10000)
	if err != nil {
		logger.Error("failed to create cache", "error", err)
		os.Exit(1)
	}
	logger.Info("verse cache created", slog.Int("size", 10000))

	// 9. Create Bible service.
	bibleService := service.NewBibleService(provider, aliasResolver, botRepo, verseCache, logger)
	logger.Info("bible service created")

	// 10. Populate FTS index for each Bible version.
	for _, v := range versions {
		if err := service.EnsureFTSIndex(ctx, botRepo, v.Repo, v.Code, v.FilePath, logger); err != nil {
			logger.Error("failed to ensure fts index", slog.String("version", v.Code), "error", err)
			os.Exit(1)
		}
	}

	// 11. Create Discord bot.
	discordBot, err := discord.NewBot(cfg.DiscordToken, bibleService, provider, botRepo, cfg.DefaultBible, logger)
	if err != nil {
		logger.Error("failed to create discord bot", "error", err)
		os.Exit(1)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := discordBot.Close(shutdownCtx); err != nil {
			logger.Error("closing discord bot", "error", err)
		}
	}()
	logger.Info("discord bot created")

	// 12. Set up graceful shutdown.
	ctx, cancel := context.WithCancel(context.Background())
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		sig := <-sigCh
		logger.Info("received shutdown signal", slog.String("signal", sig.String()))
		cancel()
	}()
	defer func() {
		signal.Stop(sigCh)
		cancel()
	}()

	// 13. Start bot (blocks until context cancelled).
	if err := discordBot.Start(ctx); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("discord bot exited with error", "error", err)
		os.Exit(1)
	}

	logger.Info("shutdown complete")
}
