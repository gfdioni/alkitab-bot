-- Reference-only schema for the Bible database (assets/alkitab-*.sqlite).
--
-- This file exists so sqlc can generate types/queries against a known
-- schema. sqlc never creates or migrates this database - the Bible SQLite
-- files are read-only and ship pre-built. Do not run this file as a
-- migration.
--
-- Actual on-disk schema (verified against assets/alkitab-tb.sqlite):
--   metadata(key, value)
--   book(id, book_reference_id, testament_reference_id, name)
--   verse(id, book_id, chapter, verse, text)

CREATE TABLE book (
    id                     INTEGER PRIMARY KEY,
    book_reference_id      INTEGER,
    testament_reference_id INTEGER,
    name                   VARCHAR(50)
);

CREATE TABLE verse (
    id       INTEGER PRIMARY KEY,
    book_id  INTEGER,
    chapter  INTEGER,
    verse    INTEGER,
    text     TEXT,
    FOREIGN KEY (book_id) REFERENCES book (id)
);

CREATE TABLE metadata (
    key   VARCHAR(64) PRIMARY KEY,
    value TEXT
);

-- Deliberately no CREATE INDEX / CREATE VIRTUAL TABLE here.
--
-- The spec is explicit and repeated: this database is never modified, never
-- migrated, mode=ro at all times. The shipped file already carries
-- ix_verse_book_id, ix_verse_chapter, ix_book_name etc. (verified against
-- assets/alkitab-tb.sqlite). A composite (book_id, chapter, verse) index
-- would help, but adding it means opening rw at least once, which
-- contradicts the immutability guarantee. verse has ~31k rows and book has
-- 66 - single-column index + in-memory filter, or a 66-row scan, both land
-- well under the 0.2ms target without a composite index. Confirmed later
-- with EXPLAIN QUERY PLAN + benchmarks (internal/benchmark).
--
-- Full-text search lives in bot.sqlite instead (see bot_schema.sql,
-- verse_fts), populated once at startup via ATTACH + SELECT, which reads
-- this database without writing to it.
