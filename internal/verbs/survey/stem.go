package surveyverb

import (
	"path"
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

// Hints are tested by hand, not by a regular expression: the test runs
// for each stem that names a file, and most such stems have no hint.

// isGap reports whether c may sit between a hint and the stem, on either
// side: a space, a quote, a backtick, a bracket (open or close), "*" for
// Markdown emphasis, or one of ",", ":" and ";".
func isGap(c byte) bool {
	switch c {
	case ' ', '\t', ',', ':', ';', '"', '\'', '`', '(', ')', '[', ']', '*':
		return true
	}
	return false
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isUpper(c byte) bool { return c >= 'A' && c <= 'Z' }

func isLetter(c byte) bool { return isUpper(c) || c >= 'a' && c <= 'z' }

func isBlank(c byte) bool { return c == ' ' || c == '\t' }

// wordBefore returns the run of letters that ends at b's end, and the
// index where it starts. The run is empty when a digit, "_" or a letter
// run that starts the text does not end the word: a letter or digit
// before it makes it part of a longer token.
func wordBefore(b []byte) (string, int) {
	k := len(b)
	for k > 0 && isLetter(b[k-1]) {
		k--
	}
	if k > 0 && (isDigit(b[k-1]) || b[k-1] == '_') {
		return "", len(b)
	}
	return string(b[k:]), k
}

// plainCase reports whether w is in lower case, or has a capital first
// letter and lower case after it. An all-capital word is not a hint: it
// is SQL, as in "SELECT * FROM MIGRATIONS".
func plainCase(w string) bool {
	if w == "" {
		return false
	}
	return w[1:] == strings.ToLower(w[1:]) && (w[0] == strings.ToLower(w[:1])[0] || isUpper(w[0]))
}

var (
	leadWords    = map[string]bool{"see": true, "per": true, "from": true, "under": true}
	sectionWords = map[string]bool{
		"section": true, "sections": true, "subsection": true, "subsections": true,
		"entry": true, "step": true, "item": true, "rule": true,
	}
	// notID holds the letters of a token that looks like an ID but is an
	// encoding, a hash or a similar name: UTF8, BASE64, SHA256, MD5.
	notID = map[string]bool{
		"UTF": true, "BASE": true, "SHA": true, "MD": true, "CRC": true,
		"AES": true, "RSA": true, "IPV": true,
	}
)

// word returns the lower-case form of w when w has a plain case.
func word(w string) string {
	if !plainCase(w) {
		return ""
	}
	return strings.ToLower(w)
}

// hintKind tells what a hint before a stem is.
type hintKind int

const (
	noHint   hintKind = iota
	markHint          // a section mark or an ID, with a number
	wordHint          // a section word, with a number
)

// hintBefore reports whether a hint is just before the stem that starts at
// line[i]. Only gap bytes sit between them. The hint is a lead word, or a
// number hint with an optional "of" between it and the stem. An "in" may
// sit there only after a section mark or an ID.
func hintBefore(line []byte, i int) bool {
	e := i
	for e > 0 && isGap(line[e-1]) {
		e--
	}
	if e == 0 {
		return false
	}
	w, start := wordBefore(line[:e])
	switch lw := word(w); {
	case leadWords[lw]:
		return true
	case lw == "to":
		p := start
		for p > 0 && isBlank(line[p-1]) {
			p--
		}
		if p < start {
			if a, _ := wordBefore(line[:p]); word(a) == "according" {
				return true
			}
		}
	}
	conn := ""
	if w == "of" || w == "in" {
		conn = w
		e = start
		for e > 0 && isGap(line[e-1]) {
			e--
		}
	}
	switch numberHint(line[:e]) {
	case markHint:
		return true
	case wordHint:
		return conn != "in"
	}
	return false
}

// numberHint tells whether b ends with a number hint: a section mark and
// a number, an ID, or a section word and a number.
func numberHint(b []byte) hintKind {
	e := len(b)
	k := e
	for k > 0 && (isDigit(b[k-1]) || b[k-1] == '.' || b[k-1] == '-') {
		k--
	}
	for k < e && !isDigit(b[k]) {
		k++
	}
	if k == e {
		return noHint
	}
	p := k
	for p > 0 && isBlank(b[p-1]) {
		p--
	}
	if p >= 2 && b[p-2] == 0xC2 && (b[p-1] == 0xA7 || b[p-1] == 0xB6) {
		return markHint
	}
	if p < k && sectionWords[word(firstWord(b[:p]))] {
		return wordHint
	}
	q := k
	for q < e && isDigit(b[q]) {
		q++
	}
	if q == e && idBefore(b, k) {
		return markHint
	}
	return noHint
}

// firstWord returns the run of letters that ends b.
func firstWord(b []byte) string {
	w, _ := wordBefore(b)
	return w
}

// idBefore reports whether the digits that start at b[k] follow an ID:
// one to six capital letters and an optional "-".
func idBefore(b []byte, k int) bool {
	q := k
	if q > 0 && b[q-1] == '-' {
		q--
	}
	l := q
	for l > 0 && isUpper(b[l-1]) {
		l--
	}
	if n := q - l; n < 1 || n > 6 || notID[string(b[l:q])] {
		return false
	}
	return l == 0 || (!pathtext.Alnum(b[l-1]) && b[l-1] != '_')
}

// hintAfter reports whether a hint follows the stem that ends at line[j].
// Only gap bytes sit between them. The hint is a section mark, an ID or a
// section word, each with a number.
func hintAfter(line []byte, j int) bool {
	k := j
	for k < len(line) && isGap(line[k]) {
		k++
	}
	m := k
	for m+1 < len(line) && line[m] == 0xC2 && (line[m+1] == 0xA7 || line[m+1] == 0xB6) {
		m += 2
	}
	if m > k {
		for m < len(line) && isBlank(line[m]) {
			m++
		}
		return m < len(line) && isDigit(line[m])
	}
	l := k
	for l < len(line) && isLetter(line[l]) {
		l++
	}
	letters := string(line[k:l])
	if sectionWords[word(letters)] {
		n := l
		for n < len(line) && isBlank(line[n]) {
			n++
		}
		if n > l && n < len(line) && isDigit(line[n]) {
			return true
		}
	}
	// An ID: capital letters, an optional "-", digits, and the end of the
	// token.
	for u := k; u < l; u++ {
		if !isUpper(line[u]) {
			return false
		}
	}
	if n := l - k; n < 1 || n > 6 || notID[letters] {
		return false
	}
	if l < len(line) && line[l] == '-' {
		l++
	}
	d := l
	for d < len(line) && isDigit(line[d]) {
		d++
	}
	return d > l && (d == len(line) || (!pathtext.Alnum(line[d]) && line[d] != '_'))
}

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
	return hintBefore(line, i) || hintAfter(line, j)
}
