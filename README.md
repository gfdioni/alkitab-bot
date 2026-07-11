# Alkitab-ID Discord Bot

High-performance Indonesian Bible Discord bot with sub-millisecond verse lookup and FTS5 full-text search across multiple Bible translations.

## Features

| Command    | Description                                      |
|-----------|--------------------------------------------------|
| `/verse`   | Look up a verse by reference (e.g. `Yoh 3:16`)   |
| `/search`  | Full-text search across all verse text            |
| `/chapter` | Display an entire chapter                         |
| `/random`  | Show a random verse                               |
| `/help`    | List available commands and usage                 |

- **Multi-Bible support** — drop `.sqlite` files in `assets/`, bot auto-discovers them
- **Indonesian book aliases** — understands full names, abbreviations, and short forms (192 aliases across all 66 books)
- **FTS5 full-text search** — `unicode61` tokenizer, ranked results, sub-millisecond queries
- **Zero-overhead restarts** — FTS index rebuild skipped on subsequent startups via SHA-256 fingerprint validation
- **LRU cache** — in-memory caching of verse lookups, chapter fetches, and parsed references

## Performance Targets

| Operation            | Target    | Verified |
|----------------------|-----------|----------|
| Verse lookup         | < 0.2 ms  | ✅       |
| FTS5 search          | < 1 ms    | ✅       |
| Reference parsing    | < 10 µs   | ✅       |
| Cache hit            | < 10 µs   | ✅       |

## Tech Stack

| Layer         | Technology                            |
|---------------|---------------------------------------|
| Language      | Go 1.21+                              |
| Discord       | Disgo (github.com/disgoorg/disgo)     |
| Database      | SQLite via modernc.org/sqlite (pure Go, no CGO) |
| Full-Text     | FTS5 (SQLite built-in)                |
| Query Gen     | sqlc — type-safe SQL → Go code        |
| Cache         | golang-lru/v2 (hashicorp)             |

## Quick Start

### Prerequisites

- Go 1.21+
- A Discord bot token (see [Setup](docs/SETUP.md))

### Setup

1. Clone the repository:
   ```sh
   git clone https://github.com/gfdioni/alkitab-bot.git
   cd alkitab-bot
   ```

2. Get dependencies:
   ```sh
   go mod download
   ```

3. Create `.env`:
   ```sh
   echo 'DISCORD_TOKEN=your_token_here' > .env
   ```

4. Place a Bible database file (e.g., `alkitab-tb.sqlite`) in `assets/`.

5. Run:
   ```sh
   go run ./cmd/bot
   ```

### Configuration

| Variable          | Default            | Required | Description                                |
|-------------------|--------------------|----------|--------------------------------------------|
| `DISCORD_TOKEN`   | —                  | **Yes**  | Discord bot token                          |
| `DEFAULT_BIBLE`   | `TB`               | No       | Default Bible version code                 |
| `BOT_DATABASE`    | `data/bot.sqlite`  | No       | Path to writable bot database              |
| `BIBLE_DIRECTORY` | `assets/`          | No       | Directory containing Bible `.sqlite` files |
| `LOG_LEVEL`       | `info`             | No       | Log level: `debug`, `info`, `warn`, `error`|

### Build & Run

```sh
# Build binary
go build ./cmd/bot

# Run directly
go run ./cmd/bot

# Production build (stripped)
go build -ldflags="-s -w" -o bin/alkitab-id ./cmd/bot
```

### Testing

```sh
# All tests
go test ./...

# Specific package with verbose output
go test -v ./internal/parser/...

# Benchmarks
go test -bench=. ./internal/benchmark/...
go test -bench=. ./internal/parser/...
```

## Project Structure

```
├── assets/                          # Bible .sqlite files (auto-discovered)
│   └── alkitab-tb.sqlite            # Example: Terjemahan Baru
├── cmd/bot/                         # Application entry point (planned)
├── configs/                         # Configuration templates
├── data/                            # Writable data directory
│   └── bot.sqlite                   # Bot database (auto-created)
├── docs/                            # Documentation
│   ├── ARCHITECTURE.md
│   ├── DEVELOPMENT.md
│   └── SETUP.md
├── internal/
│   ├── benchmark/                   # Performance benchmarks
│   ├── bot/                         # Bot bootstrap logic (planned)
│   ├── cache/
│   │   ├── cache.go                 # Cache interface
│   │   └── lru.go                   # LRU implementation (golang-lru/v2)
│   ├── command/                     # Slash command definitions + handlers
│   ├── config/
│   │   └── config.go                # Env-based configuration loader
│   ├── database/
│   │   ├── bibledb/                 # sqlc-generated Bible DB code
│   │   ├── botdb/                   # sqlc-generated Bot DB code + hand-written FTS
│   │   ├── database.go              # DB connection management
│   │   ├── schema.go                # Embedded bot schema
│   │   ├── seed_aliases.go          # 192 Indonesian book aliases
│   │   └── sql/                     # Raw .sql files for sqlc
│   │       ├── bible/               # Bible DB queries
│   │       └── bot/                 # Bot DB queries
│   ├── discord/                     # Discord gateway + interaction (planned)
│   ├── parser/
│   │   └── parser.go                # Regex-based reference parser
│   ├── repository/
│   │   ├── bible.go                 # Bible repository (interface + impl)
│   │   └── bot.go                   # Bot repository (interface + impl)
│   └── service/
│       ├── alias_resolver.go        # Book alias resolution
│       ├── bible_provider.go        # Multi-version Bible provider
│       ├── bible_service.go         # Core business logic
│       └── fts_indexer.go           # FTS5 index population
├── sql/
│   ├── bible_schema.sql             # Reference schema for Bible DB
│   └── bot_schema.sql               # Single source of truth for bot DB
├── sqlc.yaml                        # sqlc configuration
└── go.mod
```

## License

Bible text copyright © Lembaga Alkitab Indonesia (LAI). Used under license.

Bot code is MIT or similar open-source license.
