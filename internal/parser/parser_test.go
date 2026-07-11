package parser

import (
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    Reference
		wantErr bool
	}{
		// --- Standard formats ---
		{
			name:  "book chapter verse",
			input: "Yohanes 3:16",
			want:  Reference{Book: "Yohanes", Chapter: 3, VerseStart: 16},
		},
		{
			name:  "alias chapter verse",
			input: "Yoh 3:16",
			want:  Reference{Book: "Yoh", Chapter: 3, VerseStart: 16},
		},
		{
			name:  "whole chapter",
			input: "Yohanes 3",
			want:  Reference{Book: "Yohanes", Chapter: 3},
		},
		{
			name:  "verse range",
			input: "Yohanes 3:16-18",
			want:  Reference{Book: "Yohanes", Chapter: 3, VerseStart: 16, VerseEnd: 18, IsRange: true},
		},
		{
			name:  "mazmur whole chapter",
			input: "Mazmur 23",
			want:  Reference{Book: "Mazmur", Chapter: 23},
		},
		{
			name:  "mazmur alias",
			input: "Mzm 23",
			want:  Reference{Book: "Mzm", Chapter: 23},
		},
		{
			name:  "numbered book with space",
			input: "1 Korintus 13",
			want:  Reference{Book: "1 Korintus", Chapter: 13},
		},
		{
			name:  "numbered book no space",
			input: "1Kor 13",
			want:  Reference{Book: "1Kor", Chapter: 13},
		},
		{
			name:  "numbered book with verse",
			input: "1Kor 13:4",
			want:  Reference{Book: "1Kor", Chapter: 13, VerseStart: 4},
		},
		{
			name:  "numbered book with verse range",
			input: "1Kor 13:4-8",
			want:  Reference{Book: "1Kor", Chapter: 13, VerseStart: 4, VerseEnd: 8, IsRange: true},
		},
		{
			name:  "kejadian alias",
			input: "Kej 1:1",
			want:  Reference{Book: "Kej", Chapter: 1, VerseStart: 1},
		},
		{
			name:  "wahyu alias",
			input: "Why 22",
			want:  Reference{Book: "Why", Chapter: 22},
		},
		{
			name:  "mazmur with range",
			input: "Mzm 23:1-3",
			want:  Reference{Book: "Mzm", Chapter: 23, VerseStart: 1, VerseEnd: 3, IsRange: true},
		},

		// --- Whitespace tolerance ---
		{
			name:  "extra spaces between words",
			input: "Yohanes   3:16",
			want:  Reference{Book: "Yohanes", Chapter: 3, VerseStart: 16},
		},
		{
			name:  "extra spaces in numbered book",
			input: "1   Korintus 13",
			want:  Reference{Book: "1 Korintus", Chapter: 13},
		},
		{
			name:  "leading and trailing spaces",
			input: "  Kej 1:1  ",
			want:  Reference{Book: "Kej", Chapter: 1, VerseStart: 1},
		},
		{
			name:  "tabs between tokens",
			input: "Mzm\t23",
			want:  Reference{Book: "Mzm", Chapter: 23},
		},

		// --- Case insensitivity ---
		{
			name:  "uppercase",
			input: "YOHANES 3:16",
			want:  Reference{Book: "YOHANES", Chapter: 3, VerseStart: 16},
		},
		{
			name:  "mixed case",
			input: "yOhAnEs 3:16",
			want:  Reference{Book: "yOhAnEs", Chapter: 3, VerseStart: 16},
		},
		{
			name:  "numbered book uppercase",
			input: "1KOR 13",
			want:  Reference{Book: "1KOR", Chapter: 13},
		},

		// --- Edge: no space between book and chapter ---
		{
			name:  "no space book chapter",
			input: "Mzm23",
			want:  Reference{Book: "Mzm", Chapter: 23},
		},
		{
			name:  "no space numbered book",
			input: "1Kor13",
			want:  Reference{Book: "1Kor", Chapter: 13},
		},

		// --- Error cases ---
		{
			name:    "empty string",
			input:   "",
			wantErr: true,
		},
		{
			name:    "only whitespace",
			input:   "   ",
			wantErr: true,
		},
		{
			name:    "no book name",
			input:   "3:16",
			wantErr: true,
		},
		{
			name:    "no chapter number",
			input:   "Yohanes",
			wantErr: true,
		},
		{
			name:    "trailing colon",
			input:   "Yoh 3:",
			wantErr: true,
		},
		{
			name:    "verse range start > end",
			input:   "Mzm 23:10-5",
			wantErr: true,
		},
		{
			name:    "verse range equal",
			input:   "Mzm 23:5-5",
			wantErr: true,
		},
		{
			name:    "verse zero",
			input:   "Kej 1:0",
			wantErr: true,
		},
		{
			name:    "non-numeric chapter",
			input:   "Yohanes abc",
			wantErr: true,
		},
		{
			name:    "garbage input",
			input:   "!@#$%^",
			wantErr: true,
		},
		{
			name:    "multiple colons",
			input:   "Yoh 3:16:18",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("Parse(%q) error = %v, wantErr = %v", tt.input, err, tt.wantErr)
				return
			}
			if err == nil && got != tt.want {
				t.Errorf("Parse(%q) = %+v, want %+v", tt.input, got, tt.want)
			}
		})
	}
}

// ---- Benchmark ----

var benchRef Reference // sink to prevent compiler elimination

func BenchmarkParse(b *testing.B) {
	inputs := []string{
		"Yohanes 3:16",
		"Yoh 3:16",
		"Yohanes 3",
		"Yohanes 3:16-18",
		"Mazmur 23",
		"Mzm 23",
		"1 Korintus 13",
		"1Kor 13",
		"Kej 1:1",
		"Why 22",
		"1Kor 13:4-8",
		"Mzm 23:1-3",
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, input := range inputs {
			benchRef, _ = Parse(input)
		}
	}
}
