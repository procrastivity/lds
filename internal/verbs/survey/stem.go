package surveyverb

import (
	"path"
	"regexp"
	"strings"

	"github.com/procrastivity/lds/internal/pathtext"
)

// minStemLetters is the fewest upper-case letters that a stem needs to
// count as a stem citation.
const minStemLetters = 6

// stemTargets returns the Markdown files that a bare stem can cite, by
// stem. A stem is upper case: letters, digits, "_" and "-", with at least
// minStemLetters letters, and it starts with a letter. It names one file
// only: no other Markdown file has the same stem in any case, and the stem
// is not generic. md lists every Markdown file, and cite lists the files
// that a stem can name, so a page that lds manages is never a target.
func stemTargets(md, cite []string) map[string]string {
	count := map[string]int{}
	stemOf := func(p string) string {
		b := path.Base(p)
		return strings.TrimSuffix(b, path.Ext(b))
	}
	for _, p := range md {
		count[strings.ToLower(stemOf(p))]++
	}
	out := map[string]string{}
	for _, p := range cite {
		stem := stemOf(p)
		if count[strings.ToLower(stem)] == 1 && !genericStems[strings.ToLower(stem)] && upperStem(stem) {
			out[stem] = p
		}
	}
	return out
}

// upperStem reports whether s is an upper-case stem: it starts with a
// letter, holds only upper-case letters, digits, "_" and "-", and has at
// least minStemLetters letters.
func upperStem(s string) bool {
	letters := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z':
			letters++
		case c >= '0' && c <= '9' || c == '_' || c == '-':
			if i == 0 {
				return false
			}
		default:
			return false
		}
	}
	return letters >= minStemLetters
}

const (
	// sectionWord is a section word with a number.
	sectionWord = `(?i:\b(?:sections?|entry|step|item|rule)\s+\d[\d.]*)`
	// idHint is an ID: capital letters, an optional "-", and digits.
	idHint = `\b[A-Z]{1,6}-?\d+`
	// markHint is a section mark or a paragraph mark with a number.
	markHint = `[§¶]+\s*\d[\d.\-–]*`
	// gap is what may sit between a hint before and the stem: a quote, a
	// bracket or a space.
	gap = "[\\s\"'`(\\[*_]*"
	// connector is the "of" or "in" that may follow a number hint, as in
	// "§5.3 of DECISIONS".
	connector = `[\s,;:)]*(?i:(?:of|in)\s+)?`
)

// hintBefore matches, at the end of the text before a stem, a hint: a lead
// word, or a section mark, an ID or a section word with a number. A number
// hint may have "of" or "in" between it and the stem.
var hintBefore = regexp.MustCompile(`(?:(?i:\b(?:see|per|from|under|according\s+to))|(?:` +
	sectionWord + `|` + markHint + `|` + idHint + `)` + connector + `)` + gap + `$`)

// hintAfter matches, at the start of the text after a stem, a hint: a
// section mark, an ID or a section word, each with a number. Only a space
// or one of ",:;([-" may sit between the stem and the hint.
var hintAfter = regexp.MustCompile(`^[\s,:;(\[\-–—]*(?:[§¶]+\s*\d|[A-Z]{1,6}-?\d+\b|(?i:(?:sections?|entry|step|item|rule)\s+\d))`)

// hintWindow is the most bytes before a stem that the hint test reads.
const hintWindow = 40

// stemCitations returns the files that line cites by a stem with a hint.
// It reads the stem tokens of the line first, looks each up in stems, and
// tests the hint only for a stem that names a file. The token boundary is
// the one of a base name: a "." or a path character that continues the
// stem makes it a file name, which the base-name rule handles.
func stemCitations(line []byte, stems map[string]string) []string {
	var out []string
	for i := 0; i < len(line); {
		if !tokenChar(line[i]) {
			i++
			continue
		}
		j := i
		for j < len(line) && tokenChar(line[j]) {
			j++
		}
		if j-i >= minStemLetters && line[i] >= 'A' && line[i] <= 'Z' &&
			(i == 0 || (line[i-1] != '.' && line[i-1] != '/')) && pathtext.EndBoundary(line, j) {
			if p, ok := stems[string(line[i:j])]; ok && hasHint(line, i, j) {
				out = append(out, p)
			}
		}
		i = j
	}
	return out
}

// tokenChar reports whether c can be part of a stem token.
func tokenChar(c byte) bool {
	return pathtext.Alnum(c) || c == '_' || c == '-'
}

// hasHint reports whether a hint is next to the stem at line[i:j].
func hasHint(line []byte, i, j int) bool {
	from := max(0, i-hintWindow)
	return hintBefore.Match(line[from:i]) || hintAfter.Match(line[j:])
}
