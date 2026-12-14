// Package markdown is the line-oriented Markdown scanner behind `lds check`.
// It is a deliberately bounded subset of Markdown, not a full parser: it
// masks code (fenced, indented and inline), extracts links with two regular
// expressions, and indexes ATX headings with GitHub-style slugs. Where the
// subset cannot be sure, it says so (a Skip, or a give-up reason) instead of
// guessing.
package markdown

import (
	"regexp"
	"strings"
)

// Page is one parsed Markdown file. All slices are indexed by line: index i
// is line i+1.
type Page struct {
	// Lines holds the raw lines, with any trailing CR removed. A final
	// newline does not add an empty line.
	Lines []string
	// Prose holds each line with code masked: a line inside a fenced or
	// indented code block (or YAML front matter) is empty, and each inline
	// code span becomes one space.
	Prose []string
	// Code is true for each line inside a fenced or indented code block,
	// including the fence lines, and for front matter lines.
	Code []bool
	// Fences lists the fenced code blocks in order.
	Fences []Block
}

// Block is one fenced code block. Start and End are the 1-based lines of
// the opening and closing fences. An unclosed fence runs to the last line,
// and Closed is false.
type Block struct {
	Start, End int
	Closed     bool
}

var (
	quotePrefix = regexp.MustCompile(`^(?: {0,3}>[ ]?)+`)
	listMarker  = regexp.MustCompile(`^ {0,3}(?:[-+*]|[0-9]{1,9}[.)])(?:[ \t]|$)`)
	atxHeading  = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*)|$)`)
)

// Parse scans content into a Page. It never fails: unsupported constructs
// are left as prose.
func Parse(content string) *Page {
	lines := strings.Split(content, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	p := &Page{
		Lines: lines,
		Prose: make([]string, len(lines)),
		Code:  make([]bool, len(lines)),
	}
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}

	start := frontMatterEnd(lines)
	for i := 0; i < start; i++ {
		p.Code[i] = true
	}

	var (
		fence          byte
		fenceLen       int
		fenceStart     int
		inList         bool
		prevBlank      = true
		prevIndentCode bool
	)
	for i := start; i < len(lines); i++ {
		line := lines[i]
		body := StripQuote(line)
		indent := indentWidth(body)
		trimmed := strings.TrimLeft(body, " \t")

		if fence != 0 {
			p.Code[i] = true
			if closesFence(trimmed, fence, fenceLen) {
				p.Fences = append(p.Fences, Block{Start: fenceStart, End: i + 1, Closed: true})
				fence = 0
				prevBlank = false
			}
			continue
		}
		if ch, run, ok := opensFence(trimmed); ok && (indent <= 3 || inList) {
			fence, fenceLen, fenceStart = ch, run, i+1
			p.Code[i] = true
			prevBlank, prevIndentCode = false, false
			continue
		}

		blank := strings.TrimSpace(body) == ""
		if blank {
			prevBlank = true
			p.Prose[i] = line
			continue
		}
		// An indented line is code only where it cannot be a list item's
		// continuation, and only after a blank line (an indented line
		// cannot interrupt a paragraph).
		if indent >= 4 && !inList && (prevBlank || prevIndentCode) {
			p.Code[i] = true
			prevIndentCode, prevBlank = true, false
			continue
		}
		prevIndentCode = false

		switch {
		case listMarker.MatchString(body):
			inList = true
		case indent == 0 && (prevBlank || atxHeading.MatchString(body)):
			inList = false
		}
		prevBlank = false
		p.Prose[i] = WithoutCodeSpans(line)
	}
	if fence != 0 {
		p.Fences = append(p.Fences, Block{Start: fenceStart, End: len(lines), Closed: false})
	}
	return p
}

// StripQuote removes leading blockquote markers ("> ") from line.
func StripQuote(line string) string {
	if loc := quotePrefix.FindStringIndex(line); loc != nil {
		return line[loc[1]:]
	}
	return line
}

// frontMatterEnd returns the number of lines in a leading YAML front matter
// block ("---" to "---" or "..."), or 0 when there is none.
func frontMatterEnd(lines []string) int {
	if len(lines) == 0 || lines[0] != "---" {
		return 0
	}
	for i := 1; i < len(lines); i++ {
		if lines[i] == "---" || lines[i] == "..." {
			return i + 1
		}
	}
	return 0
}

// indentWidth counts leading columns; a tab advances to the next multiple
// of four.
func indentWidth(s string) int {
	w := 0
	for _, c := range s {
		switch c {
		case ' ':
			w++
		case '\t':
			w += 4 - w%4
		default:
			return w
		}
	}
	return w
}

// opensFence reports whether trimmed opens a fenced code block: three or
// more backticks or tildes. A backtick in a backtick fence's info string
// makes the line prose.
func opensFence(trimmed string) (byte, int, bool) {
	if len(trimmed) < 3 || (trimmed[0] != '`' && trimmed[0] != '~') {
		return 0, 0, false
	}
	ch := trimmed[0]
	run := 0
	for run < len(trimmed) && trimmed[run] == ch {
		run++
	}
	if run < 3 {
		return 0, 0, false
	}
	if ch == '`' && strings.ContainsRune(trimmed[run:], '`') {
		return 0, 0, false
	}
	return ch, run, true
}

// closesFence reports whether trimmed closes a fence of ch with at least
// length characters and nothing after them.
func closesFence(trimmed string, ch byte, length int) bool {
	run := 0
	for run < len(trimmed) && trimmed[run] == ch {
		run++
	}
	return run >= length && strings.TrimSpace(trimmed[run:]) == ""
}

// WithoutCodeSpans replaces each inline code span in line with one space.
// An unmatched backtick run stays as text.
func WithoutCodeSpans(line string) string {
	masked, _ := maskCodeSpans(line)
	return masked
}

// maskCodeSpans is WithoutCodeSpans that also returns, for each byte
// offset of the masked line (and for its end), the matching offset in line.
func maskCodeSpans(line string) (string, []int) {
	var out strings.Builder
	raw := make([]int, 0, len(line)+1)
	for i := 0; i < len(line); {
		if line[i] != '`' {
			out.WriteByte(line[i])
			raw = append(raw, i)
			i++
			continue
		}
		end := i
		for end < len(line) && line[end] == '`' {
			end++
		}
		closing := closingRun(line, end, end-i)
		if closing < 0 {
			out.WriteString(line[i:end])
			for k := i; k < end; k++ {
				raw = append(raw, k)
			}
			i = end
			continue
		}
		out.WriteByte(' ')
		raw = append(raw, i)
		i = closing
	}
	raw = append(raw, len(line))
	return out.String(), raw
}

// closingRun finds the next backtick run of exactly n backticks at or after
// from, and returns the index just past it, or -1.
func closingRun(s string, from, n int) int {
	for j := from; j < len(s); j++ {
		if s[j] != '`' {
			continue
		}
		k := j
		for k < len(s) && s[k] == '`' {
			k++
		}
		if k-j == n {
			return k
		}
		j = k - 1
	}
	return -1
}
