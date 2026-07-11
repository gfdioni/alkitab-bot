// Package command defines slash command definitions and event handlers for
// BibleBot ID's Discord interface.
//
// Architecture:
//   - AllCommands returns the set of discord.ApplicationCommandCreate to register.
//   - Handler routes incoming interaction events to per-command handler methods.
//   - Content formatting functions are pure string logic, tested separately
//     from the Discord runtime.
package command

import "github.com/disgoorg/disgo/discord"

// AllCommands returns the global slash command definitions for registration.
// defaultBible is interpolated into the version option descriptions so users
// see which version is used when they omit the option.
func AllCommands(defaultBible string) []discord.ApplicationCommandCreate {
	return []discord.ApplicationCommandCreate{
		discord.SlashCommandCreate{
			Name:        "verse",
			Description: "Look up a Bible verse",
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        "reference",
					Description: "Verse reference (e.g. Yoh 3:16, Kej 1:1-5)",
					Required:    true,
				},
				discord.ApplicationCommandOptionString{
					Name:        "version",
					Description: "Bible version (default: " + defaultBible + ")",
					Required:    false,
				},
			},
		},
		discord.SlashCommandCreate{
			Name:        "search",
			Description: "Search the Bible for a phrase",
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        "query",
					Description: "Search phrase",
					Required:    true,
				},
				discord.ApplicationCommandOptionString{
					Name:        "version",
					Description: "Bible version (default: " + defaultBible + ")",
					Required:    false,
				},
			},
		},
		discord.SlashCommandCreate{
			Name:        "chapter",
			Description: "Look up a whole Bible chapter",
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        "reference",
					Description: "Chapter reference (e.g. Mazmur 23, Yohanes 3)",
					Required:    true,
				},
				discord.ApplicationCommandOptionString{
					Name:        "version",
					Description: "Bible version (default: " + defaultBible + ")",
					Required:    false,
				},
			},
		},
		discord.SlashCommandCreate{
			Name:        "random",
			Description: "Get a random Bible verse",
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        "version",
					Description: "Bible version (default: " + defaultBible + ")",
					Required:    false,
				},
			},
		},
		discord.SlashCommandCreate{
			Name:        "help",
			Description: "Show command help and usage examples",
			Options:     []discord.ApplicationCommandOption{},
		},
	}
}
