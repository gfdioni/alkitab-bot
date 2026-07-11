# Development Guide

## How to Add a New Bible Version

Dropping a pre-built Bible SQLite file into the configured Bible directory is all that is needed:

```sh
cp /path/to/alkitab-bis.sqlite assets/
```

On next restart, the bot:

1. Discovers the file via `config.DiscoverBibleFiles()`
2. Derives version code from filename: `alkitab-bis.sqlite` → `BIS`
3. Opens it read-only with `database.OpenBible()`
4. Reads human-readable name from the `metadata` table
5. Creates a `BibleVersion` with its own `BibleRepository`
6. Populates a FTS5 index for the new version (first run only; subsequent startups skip via SHA-256 fingerprint validation)

New versions are automatically detected and indexed on first startup. If a Bible file is later replaced with different content, the fingerprint changes and the index is rebuilt automatically on the next restart — no manual FTS rebuild needed.

**No code changes required** unless the filename does not follow the `alkitab-<code>.sqlite` pattern. In that case, update `versionCodeFromFilename()` in `internal/service/bible_provider.go`.

### Bible Database Requirements

The Bible SQLite file must have these tables:

```sql
CREATE TABLE metadata (key VARCHAR(64) PRIMARY KEY, value TEXT);
CREATE TABLE book (id INTEGER PRIMARY KEY, name VARCHAR(50));
CREATE TABLE verse (id INTEGER PRIMARY KEY, book_id INTEGER, chapter INTEGER, verse INTEGER, text TEXT);
```

The metadata table should have a `name` key with the human-readable translation name.

## How to Add a New Slash Command

Commands are defined in `internal/command/commands.go` and handled in `internal/command/handlers.go` (planned). The pattern is:

1. **Define the command** — add a `discord.SlashCommandCreate` to the slice returned by `AllCommands()`
2. **Add a handler** — a function that receives the interaction, calls the Bible service, and sends a response
3. **Register** — add the handler to the interaction router in the Discord layer

The Bible service (`internal/service/bible_service.go`) exposes all operations needed by commands:

```go
func (s *BibleService) LookupVerse(ctx, versionCode, refStr) (LookupResult, error)
func (s *BibleService) Search(ctx, versionCode, query, limit) ([]SearchResult, error)
func (s *BibleService) RandomVerse(ctx, versionCode) (LookupResult, error)
```

### Step-by-Step

1. **Define command metadata** — add a `discord.SlashCommandCreate` to `AllCommands()` in `internal/command/commands.go`:
   ```go
   discord.SlashCommandCreate{
       Name:        "newcommand",
       Description: "Describe what it does",
       Options: []discord.ApplicationCommandOption{
           discord.ApplicationCommandOptionString{
               Name:        "param",
               Description: "A parameter",
               Required:    true,
           },
       },
   },
   ```

2. **Write handler** — create a handler function that receives the event, calls the service, and responds.

3. **Wire up** — add the handler to the Discord interaction router (in `internal/discord/`).

## How to Generate sqlc Code

The project uses `sqlc` to generate type-safe Go code from SQL queries.

### Configuration

Two sqlc packages are defined in `sqlc.yaml`:

| Package  | Queries dir                         | Schema              | Output                  |
|----------|-------------------------------------|---------------------|-------------------------|
| `bibledb`| `internal/database/sql/bible/`      | `sql/bible_schema.sql` | `internal/database/bibledb/` |
| `botdb`  | `internal/database/sql/bot/`        | `sql/bot_schema.sql`  | `internal/database/botdb/`  |

### Regenerate

```sh
sqlc generate
```

Regenerated files:
- `internal/database/bibledb/*.sql.go` — Bible DB queries
- `internal/database/botdb/*.sql.go` — Bot DB queries (except FTS5)
- `internal/database/bibledb/querier.go` — Bible DB interface
- `internal/database/botdb/querier.go` — Bot DB interface

### FTS5 Workaround

sqlc v1.27.0 cannot resolve FTS5's implicit `rank` column. The `SearchVerses` query is hand-written in `internal/database/botdb/search_fts.go` instead of generated. It follows sqlc's naming and signature conventions so callers cannot tell the difference.

## How to Run Tests

```sh
# All tests
go test ./...

# Specific package
go test -v ./internal/parser/...
go test -v ./internal/repository/...
go test -v ./internal/service/...

# With coverage
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

## How to Run Benchmarks

```sh
# Parser benchmarks
go test -bench=. ./internal/parser/...

# Database benchmarks (uses real alkitab-tb.sqlite)
go test -bench=. ./internal/benchmark/...

# Cache benchmarks
go test -bench=. ./internal/cache/...
```

Benchmarks in `internal/benchmark/` target these latency goals:

| Benchmark                   | Target  | Measures                        |
|-----------------------------|---------|---------------------------------|
| `BenchmarkVerseLookup`      | <200 µs | GetVerse against real SQLite    |
| `BenchmarkChapterLookup`    | —       | GetChapter baseline             |
| `BenchmarkBookLookup`       | —       | GetBookByName baseline          |
| `BenchmarkFTSSearch`        | <1 ms   | FTS5 search on populated index  |
| `BenchmarkVerseLookupCached`| <10 µs  | LRU cache hit path              |

## How to Build Production Binaries

```sh
# Standard build
go build -o bin/alkitab-id ./cmd/bot

# Stripped binary (smaller size)
go build -ldflags="-s -w" -o bin/alkitab-id ./cmd/bot

# Cross-compilation
GOOS=linux   GOARCH=amd64 go build -o bin/alkitab-id-linux   ./cmd/bot
GOOS=linux   GOARCH=arm64 go build -o bin/alkitab-id-arm64   ./cmd/bot
GOOS=darwin  GOARCH=amd64 go build -o bin/alkitab-id-darwin  ./cmd/bot
GOOS=windows GOARCH=amd64 go build -o bin/alkitab-id.exe     ./cmd/bot
```

## SQL Schema Management

### Bible Database (Immutable)

The Bible SQLite files are never modified by the bot. They are opened with `mode=ro&immutable=1`. The reference schema at `sql/bible_schema.sql` exists only for sqlc to generate code against — it is never executed as a migration.

### Bot Database (Writable)

The bot schema is defined in `sql/bot_schema.sql` (single source of truth). A copy is also embedded via `//go:embed` in `internal/database/schema.go` at `internal/database/bot_schema.sql`.

The schema uses `CREATE TABLE IF NOT EXISTS` and is applied on every startup. It never drops or alters existing data.

**If you change the bot schema:**
1. Edit `sql/bot_schema.sql`
2. Update `internal/database/bot_schema.sql` to match (the `go:embed` copy)
3. Add or modify sqlc queries in `internal/database/sql/bot/`
4. Run `sqlc generate`
5. Update the `BotRepository` interface in `internal/repository/bot.go` if adding new queries

## Code Style

The project follows standard Go idioms:

- **Error wrapping** — use `fmt.Errorf("context: %w", err)` everywhere
- **Context propagation** — accept `context.Context` as first parameter in all DB/repository/service methods
- **Logging** — use `log/slog` for all logging. No `fmt.Println` or `log.Printf`
- **No global mutable state** — all dependencies are injected explicitly via constructors
- **Dependency injection** — `New*` constructors accept interfaces, never global singletons
- **GoDoc** — all exported types, functions, and package declarations have doc comments
- **Interface segregation** — interfaces are defined where they are consumed, not where they are implemented

### Commit Conventions

```
package: short description

Longer explanation if needed.
```

Prefix commit messages with the package name being changed (e.g., `service: add FTS index population`, `config: fix default bible directory`).
