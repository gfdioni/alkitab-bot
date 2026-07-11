# Setup Guide

## Prerequisites

- **Go 1.21+** — [Download Go](https://go.dev/dl/)
- **Discord account** — for creating the bot application
- **Bible database file** — a pre-built `alkitab-*.sqlite` file (the TB translation is ~16 MB)
- **sqlite3 CLI** (optional) — for inspecting databases

## Step-by-Step

### 1. Clone the Repository

```sh
git clone https://github.com/gfdioni/alkitab-bot.git
cd alkitab-bot
```

### 2. Get Dependencies

```sh
go mod download
```

### 3. Create Environment File

Create a `.env` file in the project root:

```sh
echo 'DISCORD_TOKEN=your_discord_bot_token_here' > .env
```

Optionally configure other settings:

```sh
cat >> .env << 'EOF'
DEFAULT_BIBLE=TB
BOT_DATABASE=data/bot.sqlite
BIBLE_DIRECTORY=assets/
LOG_LEVEL=info
EOF
```

### 4. Place a Bible Database

Bible SQLite files follow the naming convention `alkitab-<version>.sqlite`. The version code is derived from the filename (e.g., `alkitab-tb.sqlite` → `TB`).

Place the file in `assets/`:

```sh
cp /path/to/alkitab-tb.sqlite assets/
```

Verify it is discoverable:

```sh
ls -la assets/*.sqlite
```

### 5. Create a Discord Application

1. Go to [Discord Developer Portal](https://discord.com/developers/applications)
2. Click **New Application** → give it a name (e.g., "Alkitab-ID")
3. Go to **Bot** → **Add Bot**
4. Under **Token**, click **Reset Token** → **Copy** (this is your `DISCORD_TOKEN`)
5. Enable these Privileged Gateway Intents if needed (for future features):
   - **Server Members Intent**
   - **Message Content Intent**
6. Go to **OAuth2** → **URL Generator**
   - Select scope: `applications.commands`
   - Select permission: `Send Messages`, `Embed Links`, `Read Message History`
   - Copy the generated URL and open it in a browser to invite the bot to your server

### 6. Run the Bot

```sh
go run ./cmd/bot
```

On first run, the bot:

1. Opens/creates the bot database (`data/bot.sqlite`)
2. Applies the schema (tables/indexes)
3. Seeds 192 book aliases (idempotent)
4. Discovers and opens Bible databases from `assets/`
5. Builds the alias resolver (loads aliases into memory)
6. Creates a 10,000-entry LRU verse cache
7. Populates the FTS5 search index for each Bible version
8. Connects to Discord and registers slash commands

**Expected startup output:**

```
INFO starting alkitab-bot default_bible=TB bible_directory=assets/ bot_database=data/bot.sqlite
INFO bot database opened
INFO book aliases seeded
INFO bible versions loaded count=1
INFO bible version available code=TB name=Terjemahan Baru
INFO alias resolver built
INFO verse cache created size=10000
INFO bible service created
INFO fts index populated version=TB verses=31000
INFO discord bot created
INFO discord bot started
```

### 7. Using the Bot

Slash commands are registered globally and may take up to **1 hour** to appear in Discord. During development, you can use a Discord guild ID for instant registration (see the command package documentation).

Available commands:

| Command   | Example                     | Description                |
|-----------|-----------------------------|----------------------------|
| `/verse`  | `/verse ref:Yoh 3:16`       | Look up a verse            |
| `/search` | `/search q:kasih`           | Full-text search           |
| `/chapter`| `/chapter ref:Mazmur 23`    | Display a whole chapter    |
| `/random` | `/random`                   | Random verse               |
| `/help`   | `/help`                     | Command list               |

## Troubleshooting

### Commands not appearing in Discord

- Global slash commands can take up to 1 hour to propagate
- Check the bot is online in the member list
- Re-invite the bot with the `applications.commands` scope
- Restart the bot — commands are re-registered on connect

### Invalid token error

```
failed to create discord bot: authentication failed
```

- Regenerate the token in the Discord Developer Portal
- Update `.env` with the new token
- Ensure the token is not wrapped in quotes in `.env`

### Bible file not found

```
no bible files found in assets/
```

- Verify the file exists: `ls -la assets/*.sqlite`
- Check `BIBLE_DIRECTORY` in `.env` if using a custom path
- Ensure the filename matches the pattern `alkitab-*.sqlite`

### Bot starts but no response to commands

- Check the console logs for errors
- Verify the bot has `Send Messages` and `Embed Links` permissions in the channel
- Ensure the bot is online (green dot in member list)

### Port/connection issues

No network ports are opened by the bot — it connects *outbound* to Discord's gateway (wss://). Ensure outbound WebSocket connections are allowed by your firewall.
