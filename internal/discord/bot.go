// Package discord manages the Discord bot lifecycle: connecting the gateway,
// registering slash commands, and handling shutdown.
//
// This is the outermost layer — it wires together the service layer and command
// handlers, then delegates to disgo for the Discord protocol.
package discord

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/gateway"
	"github.com/gfdioni/alkitab-bot/internal/command"
	"github.com/gfdioni/alkitab-bot/internal/repository"
	"github.com/gfdioni/alkitab-bot/internal/service"
)

// Bot manages the Discord client lifecycle and command registration.
type Bot struct {
	client       *bot.Client
	handler      *command.Handler
	defaultBible string
	logger       *slog.Logger
}

// NewBot creates a Bot, configures the disgo client, and registers the
// slash command event handler and message create listener. It does not
// connect — call Start for that.
func NewBot(
	token string,
	svc *service.BibleService,
	provider service.BibleProvider,
	botRepo repository.BotRepository,
	defaultBible string,
	logger *slog.Logger,
) (*Bot, error) {
	handler := command.NewHandler(svc, provider, botRepo, defaultBible, logger)

	client, err := disgo.New(token,
		bot.WithGatewayConfigOpts(gateway.WithIntents(
			gateway.IntentGuilds,
			gateway.IntentGuildMessages,
			gateway.IntentMessageContent,
		)),
		bot.WithEventListenerFunc(handler.Handle),
		bot.WithEventListenerFunc(handler.HandleMessageCreate),
	)
	if err != nil {
		return nil, fmt.Errorf("create disgo client: %w", err)
	}

	return &Bot{
		client:       client,
		handler:      handler,
		defaultBible: defaultBible,
		logger:       logger,
	}, nil
}

// Start opens the gateway connection and registers global slash commands.
func (b *Bot) Start(ctx context.Context) error {
	if err := b.client.OpenGateway(ctx); err != nil {
		return fmt.Errorf("open gateway: %w", err)
	}
	b.logger.Info("discord gateway connected")

	// Register global slash commands.
	commands := command.AllCommands(b.defaultBible)
	if _, err := b.client.Rest.SetGlobalCommands(b.client.ApplicationID, commands); err != nil {
		return fmt.Errorf("register global commands: %w", err)
	}
	b.logger.Info("global slash commands registered", "count", len(commands))

	// Block until SIGINT/SIGTERM cancels the context.
	<-ctx.Done()
	b.logger.Info("shutdown signal received", slog.String("reason", ctx.Err().Error()))
	return ctx.Err()
}

// Close disconnects the gateway gracefully.
// ponytail: disgo's bot.Client.Close has no return value — nothing to
// propagate. If the gateway ever fails to disconnect, disgo logs internally.
func (b *Bot) Close(ctx context.Context) error {
	b.logger.Info("discord bot shutting down")
	b.client.Close(ctx)
	b.logger.Info("discord bot disconnected")
	return nil
}
