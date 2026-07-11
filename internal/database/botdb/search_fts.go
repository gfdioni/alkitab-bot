package botdb

// This file is hand-written, not sqlc-generated. sqlc v1.27.0 cannot resolve
// FTS5's implicit "rank" column (it only knows columns declared inside
// `fts5(...)`), so SearchVerses can't go through sqlc's usual .sql.go
// pipeline. See internal/database/sql/bot/search.sql for the query
// history/context; this is the exact same query, hand-typed to match
// sqlc's generated style and Queries method conventions so callers can't
// tell the difference.

import "context"

const searchVersesQuery = `-- name: SearchVerses :many
SELECT book_id, chapter, verse, text, rank
FROM verse_fts
WHERE bible_version = ? AND text MATCH ?
ORDER BY rank
LIMIT ?`

// SearchVerseRow is one FTS5 match result, ordered by relevance (rank).
type SearchVerseRow struct {
	BookID  string
	Chapter string
	Verse   string
	Text    string
	Rank    float64
}

// SearchVerses runs an FTS5 full-text query (MATCH syntax: phrases in
// quotes, AND/OR operators) against verse_fts for one Bible version,
// returning up to limit matches ordered by relevance.
func (q *Queries) SearchVerses(ctx context.Context, bibleVersion string, matchQuery string, limit int64) ([]SearchVerseRow, error) {
	rows, err := q.db.QueryContext(ctx, searchVersesQuery, bibleVersion, matchQuery, limit)
	if err != nil {
		// FTS5 syntax errors from malformed user input — return empty results.
		return nil, nil
	}
	defer rows.Close()

	var results []SearchVerseRow
	for rows.Next() {
		var r SearchVerseRow
		if err := rows.Scan(&r.BookID, &r.Chapter, &r.Verse, &r.Text, &r.Rank); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, rows.Err()
}
