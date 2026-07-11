# Architecture

## Clean Architecture Layers

```
┌─────────────────────────────────────────────────────────┐
│                    cmd/bot/main.go                       │
│              Application entry point / DI                │
├─────────────────────────────────────────────────────────┤
│                    internal/discord/                      │
│             Discord gateway & interaction (reserved)     │
├─────────────────────────────────────────────────────────┤
│                    internal/command/                      │
│               Slash command definitions                  │
├─────────────────────────────────────────────────────────┤
│                    internal/service/                      │
│    Business logic: cache orchestration, FTS indexing     │
├─────────────────────────────────────────────────────────┤
│  internal/parser/  │  internal/repository/                │
│  Text extraction   │  Data access seam over sqlc         │
├────────────────────┼────────────────────────────────────┤
│                    │  internal/database/                   │
│   sqlc-generated   │   SQLite connection management      │
│   Go code (bibledb │   + sqlc (bibledb, botdb)           │
│   + botdb)         │                                    │
├────────────────────┴────────────────────────────────────┤
│                    SQLite databases                        │
│   assets/alkitab-*.sqlite (read-only) │ data/bot.sqlite   │
│                                      │ (writable)        │
└─────────────────────────────────────────────────────────┘
```

## Layer Responsibilities

| Package             | Responsibility                                                      |
|---------------------|---------------------------------------------------------------------|
| `cmd/bot`           | Startup, dependency injection, graceful shutdown                    |
| `internal/bot`      | Bot bootstrap, lifecycle management (directory reserved)            |
| `internal/command`  | Slash command definitions, autocomplete, handler routing              |
| `internal/config`   | Load configuration from `.env` + OS environment                     |
| `internal/database` | Open SQLite connections, manage DSNs, embed bot schema              |
| `internal/parser`   | Pure text extraction — regex-based Bible reference parsing          |
| `internal/repository` | Thin data-access seam over sqlc, converts sql.NullXxx → clean types |
| `internal/service`  | Business logic: caching, alias resolution, verse lookup, FTS index  |
| `internal/cache`    | Cache abstraction + LRU implementation                              |
| `internal/discord`  | Discord gateway connection, interaction create/reply (directory reserved) |
| `internal/benchmark`| Integration benchmarks for database and parser using real SQLite files|

## Dependency Rule

Outer layers depend inward. Inner layers never import outer.

```
cmd/bot → config, database, cache, repository, service, discord, bot
discord → service, command
command → service
service → repository, parser, cache
repository → database (sqlc-generated code)
database → sqlc, modernc.org/sqlite
```

`internal/config` and `internal/parser` have zero internal dependencies — they are leaf packages.

## Dual Database Design

### Bible Database (`assets/alkitab-*.sqlite`)

- **Read-only** — opened with `mode=ro&immutable=1`
- **Immutable** — never modified by the bot. Ships pre-built.
- **Auto-discovered** — all `.sqlite` files in `BIBLE_DIRECTORY` are loaded at startup
- **Version code** — derived from filename: `alkitab-tb.sqlite` → `TB`
- **Schema** — `book`, `verse`, `metadata` tables with pre-built indexes

### Bot Database (`data/bot.sqlite`)

- **Writable** — opened with `mode=rwc`, created if absent
- **Schema applied at startup** — `CREATE TABLE IF NOT EXISTS`, never drops data
- **Stores** — book aliases, guild settings, search history, usage stats, FTS index
- **FTS5 lives here** — because FTS5 content tables need write access to build

## Multi-Bible Version Support

The `BibleProvider` interface abstracts version resolution:

```go
type BibleProvider interface {
    GetVersion(code string) (BibleVersion, error)
    DefaultVersion() BibleVersion
    ListVersions() []BibleVersion
}
```

**How to add a new version:** Place `alkitab-XX.sqlite` in `assets/`. On next restart, the bot discovers it via `config.DiscoverBibleFiles()`, opens it, reads the metadata name, creates a `BibleVersion` with its own `BibleRepository`, and populates an FTS index for it. No code changes required.

## Caching Strategy

The `Cache` interface (in `internal/cache`) provides `Get`, `Set`, `Delete`. The production implementation is `LRUCache` backed by `golang-lru/v2` with 10,000 entries.

**What is cached:**
- Verse lookups: key `lookup:<version>:<refStr>`

**Cache key naming** (recommended convention):
| Use case      | Key pattern                                    |
|---------------|------------------------------------------------|
| Parsed ref    | `ref:<input>`                                  |
| Verse lookup  | `verse:<version>:<bookID>:<ch>:<v>`            |
| Chapter fetch | `chapter:<version>:<bookID>:<ch>`              |
| Search        | `search:<version>:<query>:<limit>`             |
| Alias lookup  | `alias:<input>`                                |

**Thread safety:** `golang-lru/v2` is internally mutex-protected. The `Cache` interface contract requires implementations to be safe for concurrent use.

## FTS5 Search Architecture

The full-text search index lives in the **writable bot database**, not the read-only Bible database. At startup, the bot validates whether the FTS index is current before deciding to rebuild:

1. Compute a SHA-256 fingerprint of each Bible `.sqlite` file
2. Compare against the stored fingerprint in the `fts_fingerprint` table
3. If matched — skip rebuild (~20ms per version)
4. If unmatched or absent — rebuild the FTS index (~0.5s per version)

**Why SHA-256?** A verse count check can match even when content has changed (e.g., corrected verse text with same row count). SHA-256 detects any file change with cryptographic certainty.

**When rebuilding occurs:** first run (no fingerprint exists), or when a Bible `.sqlite` file is replaced with different content (fingerprint changes). Subsequent startups with unchanged files skip the rebuild entirely.

**Startup performance:**
| Scenario        | Cost per version |
|-----------------|------------------|
| First run       | ~0.5s (full rebuild) |
| Subsequent runs | ~20ms (SHA-256 only) |

The fingerprint data is stored in a `fts_fingerprint` table:

```sql
CREATE TABLE IF NOT EXISTS fts_fingerprint (
    bible_version TEXT PRIMARY KEY,
    fingerprint   TEXT NOT NULL,
    file_path     TEXT NOT NULL,
    indexed_at    DATETIME DEFAULT CURRENT_TIMESTAMP
);
```

When a rebuild is needed, `PopulateFTSIndex` follows the original flow:

1. Delete existing FTS rows for the version (idempotent)
2. Read all verses via `ListAllVerses()` from the Bible DB
3. Batch-insert into `verse_fts` with `bible_version`, `book_id`, `chapter`, `verse`, `text`

FTS5 uses the `unicode61` tokenizer for Unicode-aware Indonesian text tokenization.

The hand-written `SearchVerses` function in `internal/database/botdb/search_fts.go` handles the FTS5 query because sqlc cannot resolve FTS5's implicit `rank` column.

## Error Handling Philosophy

- Wrap errors with context using `fmt.Errorf("context: %w", err)`
- Errors propagate upward through repository → service → command/discord
- `sql.ErrNoRows` is wrapped with context, never swallowed — callers decide meaning
- No panics in service or repository layers
- Fatal startup errors call `os.Exit(1)` with a clear log message
- Runtime errors are logged and returned to the user as Discord ephemeral messages

## Thread Safety

- All exported interfaces are safe for concurrent use
- `LRUCache` is mutex-protected by `golang-lru/v2`
- Repositories create no shared mutable state — each call gets fresh connections from `*sql.DB` (which is safe for concurrent use)
- Service layer holds no mutable state per-request
- No global mutable state exists in the codebase
