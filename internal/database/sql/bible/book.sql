-- name: GetBookByID :one
SELECT id, book_reference_id, testament_reference_id, name
FROM book
WHERE id = ?;

-- name: GetBookByNameNoCase :one
-- Exact, case-insensitive match. Used after the parser resolves an alias
-- to a canonical name; not a fuzzy/partial search.
SELECT id, book_reference_id, testament_reference_id, name
FROM book
WHERE name = ? COLLATE NOCASE;

-- name: ListBooks :many
SELECT id, book_reference_id, testament_reference_id, name
FROM book
ORDER BY id;
