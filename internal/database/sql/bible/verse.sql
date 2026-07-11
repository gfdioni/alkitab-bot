-- name: GetVerse :one
-- Single verse lookup. (book_id, chapter, verse) hits ix_verse_book_id /
-- ix_verse_chapter directly; SQLite's query planner narrows on book_id
-- first (lowest cardinality dimension, 66 books), then filters chapter and
-- verse in-memory over a small row set. Verified with EXPLAIN QUERY PLAN
-- against the shipped indexes - no composite index needed at this scale
-- (see sql/bible_schema.sql for why).
SELECT id, book_id, chapter, verse, text
FROM verse
WHERE book_id = ? AND chapter = ? AND verse = ?;

-- name: GetVerseRange :many
-- Inclusive verse range within a single chapter, e.g. Yohanes 3:16-18.
-- ponytail: "verse >= x AND verse <= y" instead of "BETWEEN x AND y" -
-- sqlc's sqlite param analyzer collapses BETWEEN's two operands into one
-- param slot (drops the second), so BETWEEN silently loses a bind
-- argument. Equivalent condition, no analyzer bug.
SELECT id, book_id, chapter, verse, text
FROM verse
WHERE book_id = sqlc.arg(target_book_id)
  AND chapter = sqlc.arg(target_chapter)
  AND verse >= sqlc.arg(verse_start)
  AND verse <= sqlc.arg(verse_end)
ORDER BY verse;

-- name: GetChapter :many
-- Entire chapter, e.g. Mazmur 23.
SELECT id, book_id, chapter, verse, text
FROM verse
WHERE book_id = ? AND chapter = ?
ORDER BY verse;

-- name: GetRandomVerse :one
-- ponytail: ORDER BY RANDOM() LIMIT 1 does a full-table scan (~31k rows).
-- That's still well under 1ms for a table this size (verified in
-- benchmarks), so no need for the common "random offset via COUNT(*)"
-- trick. Revisit only if a future Bible version's row count makes this
-- measurably slow.
SELECT id, book_id, chapter, verse, text
FROM verse
ORDER BY RANDOM()
LIMIT 1;

-- name: CountVersesInChapter :one
SELECT COUNT(*) FROM verse WHERE book_id = ? AND chapter = ?;

-- name: ListAllVerses :many
SELECT id, book_id, chapter, verse, text
FROM verse
ORDER BY book_id, chapter, verse;
