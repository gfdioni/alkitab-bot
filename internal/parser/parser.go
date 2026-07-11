// Package parser parses Indonesian Bible references from free text.
//
// Supported formats (case-insensitive, whitespace-tolerant):
//
//	Yohanes 3:16    → book="Yohanes", chapter=3, verse=16
//	Yoh 3:16        → book="Yoh", chapter=3, verse=16
//	Yohanes 3       → whole chapter, no verse
//	Yohanes 3:16-18 → verse range 16-18
//	1 Korintus 13   → book="1 Korintus", chapter=13
//	1Kor 13         → book="1Kor", chapter=13
//	Kej 1:1         → book="Kej", chapter=1, verse=1
//	Why 22          → book="Why", chapter=22
//
// Parse extracts the book token, chapter, and optional verse/range.
// It does NOT resolve aliases or validate book existence — that is
// the caller's responsibility (repository/service layer).
package parser

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// refRegexp matches an Indonesian Bible reference.
//
// Capture groups:
//
//	1 — book token (digit-prefixed abbreviation like "1Kor" or plain name like "Yohanes")
//	2 — chapter number
//	3 — optional verse start (after colon)
//	4 — optional verse end (after hyphen in range)
//
//nolint:lll
var refRegexp = regexp.MustCompile(`(?i)^(\d\s*[A-Za-z]+|[A-Za-z]+)\s*(\d+)(?::(\d+)(?:-(\d+))?)?$`)

// Reference holds the structured parts of a parsed Bible reference.
type Reference struct {
	// Book is the raw matched book token, normalized to single spaces
	// (e.g. "Yoh", "Mzm", "1Kor", "1 Korintus"). Not resolved to a
	// canonical name — that is the resolver's job.
	Book string

	// Chapter is the chapter number parsed from the input.
	Chapter int

	// VerseStart is the first verse of the reference. 0 means "whole
	// chapter" (no verse was given).
	VerseStart int

	// VerseEnd is the last verse of a range. 0 means either a single
	// verse (when VerseStart > 0) or a whole chapter (when VerseStart
	// is also 0).
	VerseEnd int

	// IsRange indicates whether a verse range (VerseStart–VerseEnd)
	// was explicitly specified.
	IsRange bool
}

// Parse parses input as an Indonesian Bible reference and returns a
// Reference. It returns an error when the input does not match any
// recognised format, or when verse numbers are logically invalid
// (start > end, or zero in a range).
func Parse(input string) (Reference, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return Reference{}, fmt.Errorf("empty input")
	}

	m := refRegexp.FindStringSubmatch(input)
	if m == nil {
		return Reference{}, fmt.Errorf("invalid reference format: %q", input)
	}

	book := strings.Join(strings.Fields(m[1]), " ")
	chapter, _ := strconv.Atoi(m[2])

	ref := Reference{
		Book:    book,
		Chapter: chapter,
	}

	if m[3] != "" {
		verseStart, _ := strconv.Atoi(m[3])
		if verseStart < 1 {
			return Reference{}, fmt.Errorf("verse must be >= 1, got %d", verseStart)
		}
		ref.VerseStart = verseStart

		if m[4] != "" {
			verseEnd, _ := strconv.Atoi(m[4])
			if verseEnd < 1 {
				return Reference{}, fmt.Errorf("verse must be >= 1, got %d", verseEnd)
			}
			if verseEnd <= verseStart {
				return Reference{}, fmt.Errorf("verse start (%d) must be < verse end (%d)", verseStart, verseEnd)
			}
			ref.VerseEnd = verseEnd
			ref.IsRange = true
		}
	}

	return ref, nil
}
