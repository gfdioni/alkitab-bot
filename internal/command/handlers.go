package command

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/snowflake/v2"
	"github.com/gfdioni/alkitab-bot/internal/repository"
	"github.com/gfdioni/alkitab-bot/internal/service"
)

// maxAutoVerseMessageLen is the max message length to attempt auto-verse
// detection. A valid Bible reference is always short; anything beyond this
// is almost certainly not a standalone reference.
const maxAutoVerseMessageLen = 100

// Handler routes slash command interactions and builds Discord embeds.
type Handler struct {
	svc          *service.BibleService
	provider     service.BibleProvider
	botRepo      repository.BotRepository
	defaultBible string
	logger       *slog.Logger
}

// NewHandler creates a Handler with the given dependencies.
func NewHandler(svc *service.BibleService, provider service.BibleProvider, botRepo repository.BotRepository, defaultBible string, logger *slog.Logger) *Handler {
	return &Handler{
		svc:          svc,
		provider:     provider,
		botRepo:      botRepo,
		defaultBible: defaultBible,
		logger:       logger,
	}
}

// Handle dispatches an application command interaction to the correct handler.
func (h *Handler) Handle(event *events.ApplicationCommandInteractionCreate) {
	data := event.SlashCommandInteractionData()
	switch data.CommandName() {
	case "verse":
		h.handleVerse(event)
	case "search":
		h.handleSearch(event)
	case "chapter":
		h.handleChapter(event)
	case "random":
		h.handleRandom(event)
	case "help":
		h.handleHelp(event)
	default:
		h.sendError(event, fmt.Sprintf("Unknown command: %s", data.CommandName()))
	}
}

// ---------------------------------------------------------------------------
// Embed content helpers — pure string functions, no Discord dependency for testing.
// ---------------------------------------------------------------------------

// verseContent returns the title, description, and footer text for a verse embed.
func verseContent(result service.LookupResult) (title, description, footer string) {
	switch {
	case result.IsChapter:
		title = fmt.Sprintf("📖 %s %d (%s)", result.BookName, result.Chapter, result.Version)
	case result.IsRange:
		title = fmt.Sprintf("📖 %s %d:%d-%d (%s)", result.BookName, result.Chapter, result.VerseStart, result.VerseEnd, result.Version)
	default:
		if result.VerseStart > 0 {
			title = fmt.Sprintf("📖 %s %d:%d (%s)", result.BookName, result.Chapter, result.VerseStart, result.Version)
		} else {
			title = fmt.Sprintf("📖 %s %d (%s)", result.BookName, result.Chapter, result.Version)
		}
	}
	description = service.FormatVerses(result.Verses, result.IsChapter)
	footer = "Alkitab-ID | " + result.Version
	return
}

// searchContent returns the title and description for a search results embed.
func searchContent(results []repository.SearchResult, query, version string, bookNames map[int64]string) (title, description string) {
	title = fmt.Sprintf("🔍 Search: %s (%s)", query, version)

	if len(results) == 0 {
		description = "No matches found."
		return
	}

	var sb strings.Builder
	for i, r := range results {
		if i > 0 {
			sb.WriteString("\n\n")
		}
		bookName := bookNames[r.BookID]
		if bookName == "" {
			bookName = fmt.Sprintf("Book(%d)", r.BookID)
		}
		// Truncate long text at ~200 chars for embed readability.
		text := r.Text
		if len([]rune(text)) > 200 {
			text = string([]rune(text)[:200]) + "…"
		}
		sb.WriteString(fmt.Sprintf("**%s %d:%d**\n%s", bookName, r.Chapter, r.Verse, text))
	}
	description = sb.String()
	return
}

// userErrorMessage maps service errors to user-friendly Discord messages.
func userErrorMessage(err error) string {
	switch {
	case errors.Is(err, service.ErrVerseNotFound):
		return "Verse not found. Check the reference and try again."
	case errors.Is(err, service.ErrUnknownBook):
		return "Unknown book name. Use `/help` for supported abbreviations."
	case errors.Is(err, service.ErrInvalidReference):
		return "Invalid reference format. Example: `Yoh 3:16` or `Mazmur 23`."
	default:
		return "An error occurred. Please try again."
	}
}

// errorContent returns the title and description for an error embed.
func errorContent(msg string) (title, description string) {
	return "❌ Error", msg
}

// ---------------------------------------------------------------------------
// Command handlers
// ---------------------------------------------------------------------------

func (h *Handler) handleVerse(event *events.ApplicationCommandInteractionCreate) {
	data := event.SlashCommandInteractionData()
	refStr := data.String("reference")
	version := resolveVersion(data, h.defaultBible)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result, err := h.svc.LookupVerse(ctx, version, refStr)
	if err != nil {
		h.logger.Warn("verse lookup failed", "reference", refStr, "version", version, "error", err)
		h.sendError(event, userErrorMessage(err))
		return
	}

	h.sendVerseEmbed(event, result)
}

func (h *Handler) handleChapter(event *events.ApplicationCommandInteractionCreate) {
	data := event.SlashCommandInteractionData()
	refStr := data.String("reference")
	version := resolveVersion(data, h.defaultBible)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result, err := h.svc.LookupVerse(ctx, version, refStr)
	if err != nil {
		h.logger.Warn("chapter lookup failed", "reference", refStr, "version", version, "error", err)
		h.sendError(event, userErrorMessage(err))
		return
	}

	h.sendVerseEmbed(event, result)
}

func (h *Handler) handleSearch(event *events.ApplicationCommandInteractionCreate) {
	data := event.SlashCommandInteractionData()
	query := data.String("query")
	version := resolveVersion(data, h.defaultBible)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	results, err := h.svc.Search(ctx, version, query, 10)
	if err != nil {
		h.logger.Warn("search failed", "query", query, "version", version, "error", err)
		h.sendError(event, userErrorMessage(err))
		return
	}

	// Build book name map for the result set.
	bookNames := h.buildBookNameMap(ctx, version)

	title, desc := searchContent(results, query, version, bookNames)
	embed := discord.NewEmbed().
		WithTitle(title).
		WithDescription(desc).
		WithColor(0x5865F2)
	if err := event.CreateMessage(discord.MessageCreate{Embeds: []discord.Embed{embed}}); err != nil {
		h.logger.Error("failed to send search embed", "error", err)
	}
}

func (h *Handler) handleRandom(event *events.ApplicationCommandInteractionCreate) {
	data := event.SlashCommandInteractionData()
	version := resolveVersion(data, h.defaultBible)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result, err := h.svc.RandomVerse(ctx, version)
	if err != nil {
		h.logger.Warn("random verse failed", "version", version, "error", err)
		h.sendError(event, userErrorMessage(err))
		return
	}

	h.sendVerseEmbed(event, result)
}

func (h *Handler) handleHelp(event *events.ApplicationCommandInteractionCreate) {
	title := "📖 Alkitab-ID Help"
	description := "" +
		"**/verse** `<reference>` [version]\n" +
		"Look up a Bible verse. Example: `/verse Yoh 3:16`\n\n" +
		"**/search** `<query>` [version]\n" +
		"Search the Bible for a phrase. Example: `/search kasih`\n\n" +
		"**/chapter** `<reference>` [version]\n" +
		"Look up a whole chapter. Example: `/chapter Mazmur 23`\n\n" +
		"**/random** [version]\n" +
		"Get a random Bible verse.\n\n" +
		"**Supported references:** `Yoh 3:16`, `Kej 1:1-5`, `Mazmur 23`, `1Kor 13`, `Why 22:21`"

	embed := discord.NewEmbed().
		WithTitle(title).
		WithDescription(description).
		WithColor(0x5865F2).
		WithFooterText("Alkitab-ID | " + h.defaultBible)

	if err := event.CreateMessage(discord.MessageCreate{Embeds: []discord.Embed{embed}}); err != nil {
		h.logger.Error("failed to send help embed", "error", err)
	}
}

// HandleMessageCreate listens for regular chat messages and auto-replies with
// the verse if the entire message is a valid standalone Bible reference and the
// guild has auto-verse enabled.
func (h *Handler) HandleMessageCreate(event *events.MessageCreate) {
	content := strings.TrimSpace(event.Message.Content)

	if !shouldAttemptAutoVerse(content, event.Message.Author.Bot, event.Message.Author.System, event.Message.WebhookID, event.GuildID) {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	enabled, err := h.botRepo.GetGuildAutoVerse(ctx, event.GuildID.String())
	if err != nil {
		h.logger.Warn("auto-verse: get guild setting failed", "guild_id", event.GuildID.String(), "error", err)
		return
	}
	if !enabled {
		return
	}

	result, err := h.svc.LookupVerse(ctx, h.defaultBible, content)
	if err != nil {
		// This is the routine "not a reference" path for most chat messages —
		// do not log, do not reply.
		return
	}

	title, desc, footer := verseContent(result)
	embed := discord.NewEmbed().
		WithTitle(title).
		WithDescription(desc).
		WithColor(0x5865F2).
		WithFooterText(footer)

	if _, err := event.Client().Rest.CreateMessage(event.ChannelID, discord.MessageCreate{
		Embeds:          []discord.Embed{embed},
		AllowedMentions: &discord.AllowedMentions{Parse: []discord.AllowedMentionType{}, RepliedUser: false},
	}); err != nil {
		h.logger.Error("failed to send auto-verse embed", "error", err)
	}
}

// shouldAttemptAutoVerse checks the guard conditions for auto-verse detection.
// Extracted as a pure function for testability.
func shouldAttemptAutoVerse(content string, isBot, isSystem bool, webhookID *snowflake.ID, guildID *snowflake.ID) bool {
	if isBot || isSystem {
		return false
	}
	if webhookID != nil {
		return false
	}
	if guildID == nil {
		return false
	}
	if content == "" || len(content) > maxAutoVerseMessageLen {
		return false
	}
	return true
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// resolveVersion extracts the optional version from interaction data, falling
// back to the handler's configured default.
func resolveVersion(data discord.SlashCommandInteractionData, defaultBible string) string {
	if v, ok := data.OptString("version"); ok && v != "" {
		return v
	}
	return defaultBible
}

func (h *Handler) sendVerseEmbed(event *events.ApplicationCommandInteractionCreate, result service.LookupResult) {
	title, desc, footer := verseContent(result)
	embed := discord.NewEmbed().
		WithTitle(title).
		WithDescription(desc).
		WithColor(0x5865F2).
		WithFooterText(footer)
	if err := event.CreateMessage(discord.MessageCreate{Embeds: []discord.Embed{embed}}); err != nil {
		h.logger.Error("failed to send verse embed", "error", err)
	}
}

func (h *Handler) sendError(event *events.ApplicationCommandInteractionCreate, msg string) {
	title, desc := errorContent(msg)
	embed := discord.NewEmbed().
		WithTitle(title).
		WithDescription(desc).
		WithColor(0xED4245)
	if err := event.CreateMessage(discord.MessageCreate{
		Embeds: []discord.Embed{embed},
		Flags:  discord.MessageFlagEphemeral,
	}); err != nil {
		h.logger.Error("failed to send error message", "error", err)
	}
}

// buildBookNameMap returns the pre-loaded book name map for a version.
func (h *Handler) buildBookNameMap(_ context.Context, versionCode string) map[int64]string {
	version, err := h.provider.GetVersion(versionCode)
	if err != nil {
		h.logger.Warn("build book name map: get version", "version", versionCode, "error", err)
		return map[int64]string{}
	}
	return version.BookNames
}
