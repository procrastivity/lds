package validate

import (
	"bytes"
	"fmt"
	"path"
	"strings"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/markdown"
	"github.com/procrastivity/lds/internal/shape"
)

// CodeParity is the failure for a composed page whose line count is not
// the parity sum. It is an internal failure: it never happens when
// Compose is correct.
const CodeParity = "internal.parity"

// Text is one source file as the shape verbs read it: its lines and its
// Markdown parse. Line i+1 of the file is Lines[i] and Page line i+1.
type Text struct {
	// Lines are the file's lines, as shape.SplitLines gives them.
	Lines [][]byte
	// Page is the file's parse, which tells the ATX headings outside code.
	Page *markdown.Page
	// Setext lists the lines that underline a Setext heading outside code.
	Setext []int
}

// NewText splits and parses the bytes of one source file.
func NewText(data []byte) *Text {
	page := markdown.Parse(string(data))
	return &Text{Lines: shape.SplitLines(data), Page: page, Setext: page.SetextUnderlines()}
}

// Compose returns the page that lds shape extract writes for e: the from
// ranges in order, with one blank line between two ranges and a "\n" at
// the end of a range that has none. With a header, no heading is promoted, and its lines come before the
// first range, with no blank line between. With a title, the page starts with
// "# <title>" and a blank line, and every ATX heading in the ranges moves
// by the same number of levels, so that the shallowest is H2. The bytes
// are otherwise as in the sources (but see ComposeHealed): "\r" stays, and so do indentation,
// heading text and closing # runs.
//
// texts holds the text of each source file of e. Compose fails when one
// is not there, when a range ends past its source, or when a heading
// would pass H6; Analyze reports these as findings first. A line count
// that is not the parity sum is a CodeParity failure.
func Compose(e shape.Entry, texts map[string]*Text) ([]byte, error) {
	return ComposeHealed(e, texts, nil)
}

// ComposeHealed is Compose with link healing. When e moves one source file
// whole into an other/ folder, each relative link in the page is rewritten
// so that it keeps its target (see Healer). Every other byte stays as in
// the source, and the line count is the parity sum. With a nil Healer it is
// Compose.
func ComposeHealed(e shape.Entry, texts map[string]*Text, h *Healer) ([]byte, error) {
	heal := false
	if h != nil && h.InOther(path.Clean(e.To)) {
		_, heal = wholeFile(e, texts)
	}
	want := len(e.From) - 1
	if h := e.Header; h != nil {
		t := texts[h.File]
		if t == nil {
			return nil, fmt.Errorf("compose %s: the source %s was not read", e.ID, h.File)
		}
		if h.Lines.End > len(t.Lines) {
			return nil, fmt.Errorf("compose %s: header lines %s are past the end of %s (%d lines)", e.ID, h.Lines, h.File, len(t.Lines))
		}
		want += h.Lines.Len()
	}
	for _, s := range e.From {
		t := texts[s.File]
		if t == nil {
			return nil, fmt.Errorf("compose %s: the source %s was not read", e.ID, s.File)
		}
		if s.Lines.End > len(t.Lines) {
			return nil, fmt.Errorf("compose %s: lines %s are past the end of %s (%d lines)", e.ID, s.Lines, s.File, len(t.Lines))
		}
		want += s.Lines.Len()
	}

	var out bytes.Buffer
	delta := 0
	var state healState
	if e.Title != "" {
		want += 2
		if lo, _, ok := headingLevels(e, texts); ok {
			delta = 2 - lo
		}
		out.WriteString("# " + e.Title + "\n\n")
	} else if !heal && e.Header == nil {
		// With no title and no header, a first heading that is alone at the shallowest
		// level becomes the H1 of the page. No line is added.
		delta = promoteDelta(e, texts)
	}
	if h := e.Header; h != nil {
		// The header lines come as they are: no shift, no healing.
		t := texts[h.File]
		var line []byte
		for n := h.Lines.Start; n <= h.Lines.End; n++ {
			line = t.Lines[n-1]
			out.Write(line)
		}
		if !bytes.HasSuffix(line, []byte{'\n'}) {
			out.WriteByte('\n')
		}
	}
	for i, s := range e.From {
		if i > 0 {
			out.WriteByte('\n')
		}
		t := texts[s.File]
		var line []byte
		for n := s.Lines.Start; n <= s.Lines.End; n++ {
			line = t.Lines[n-1]
			if delta != 0 {
				if level, _, ok := t.Page.ATXHeading(n); ok {
					shifted, err := shiftHeading(line, level, delta)
					if err != nil {
						return nil, fmt.Errorf("compose %s: %s line %d: %w", e.ID, s.File, n, err)
					}
					line = shifted
				}
			}
			if heal {
				line = h.healLine(line, t.Page.Code[n-1], blockStart(t, n), s.File, path.Clean(e.To), &state)
			}
			out.Write(line)
		}
		if !bytes.HasSuffix(line, []byte{'\n'}) {
			out.WriteByte('\n')
		}
	}
	data := out.Bytes()
	if err := checkParity(e.ID, data, want); err != nil {
		return nil, err
	}
	return data, nil
}

// checkParity fails with CodeParity when data does not have want lines.
func checkParity(id string, data []byte, want int) error {
	if got := shape.CountLines(data); got != want {
		return ldserr.New(CodeParity, fmt.Sprintf("entry %s: the page has %d lines, and the ranges, header, separators and title give %d; this is a bug in lds", id, got, want))
	}
	return nil
}

// promoteDelta returns the heading shift that makes the page H1 from its
// own first heading, for an entry with no title. It is 0 (no change) unless
// the first non-blank line of the first range is an ATX heading, deeper
// than H1, no range holds a Setext heading, and no other heading in the
// ranges is as shallow as it.
// Parity stays: the shift changes no line.
func promoteDelta(e shape.Entry, texts map[string]*Text) int {
	if len(e.From) == 0 {
		return 0
	}
	first := e.From[0]
	t := texts[first.File]
	if t == nil || first.Lines.End > len(t.Lines) {
		return 0
	}
	n := first.Lines.Start
	for n <= first.Lines.End && strings.TrimSpace(string(t.Lines[n-1])) == "" {
		n++
	}
	level, _, ok := t.Page.ATXHeading(n)
	if !ok || n > first.Lines.End || level == 1 {
		return 0
	}
	shallow := 0
	for _, s := range e.From {
		ft := texts[s.File]
		if ft == nil {
			return 0
		}
		for _, u := range ft.Setext {
			if u >= s.Lines.Start && u <= s.Lines.End {
				return 0 // a Setext heading has a level that is not counted
			}
		}
		for m := s.Lines.Start; m <= min(s.Lines.End, len(ft.Lines)); m++ {
			if l, _, isHeading := ft.Page.ATXHeading(m); isHeading && l <= level {
				shallow++
			}
		}
	}
	if shallow != 1 {
		return 0
	}
	return 1 - level
}

// headingLevels returns the shallowest and the deepest level of the ATX
// headings in e's ranges, outside code and outside blockquotes. ok is
// false when the ranges hold none. A range past the end of its source, or
// with no text, adds nothing.
func headingLevels(e shape.Entry, texts map[string]*Text) (lo, hi int, ok bool) {
	for _, s := range e.From {
		t := texts[s.File]
		if t == nil {
			continue
		}
		for n := s.Lines.Start; n <= min(s.Lines.End, len(t.Lines)); n++ {
			level, _, isHeading := t.Page.ATXHeading(n)
			if !isHeading {
				continue
			}
			if !ok || level < lo {
				lo = level
			}
			if !ok || level > hi {
				hi = level
			}
			ok = true
		}
	}
	return lo, hi, ok
}

// shiftHeading returns a copy of the ATX heading line, of level, with its
// opening # run moved by delta levels. The indentation, the text and any
// closing # run stay.
func shiftHeading(line []byte, level, delta int) ([]byte, error) {
	sp := 0
	for sp < len(line) && sp < 3 && line[sp] == ' ' {
		sp++
	}
	end := sp + level
	if end > len(line) || bytes.Count(line[sp:end], []byte{'#'}) != level || (end < len(line) && line[end] == '#') {
		return nil, fmt.Errorf("the line is not an H%d heading", level)
	}
	to := level + delta
	if to < 1 || to > 6 {
		return nil, fmt.Errorf("an H%d heading would become H%d", level, to)
	}
	out := make([]byte, 0, len(line)+delta)
	out = append(out, line[:sp]...)
	out = append(out, bytes.Repeat([]byte{'#'}, to)...)
	return append(out, line[end:]...), nil
}

// blockStart reports whether line n of t starts a block: it is the first
// line, or the line before it is blank or code. A definition that follows
// another real definition is tracked by healState.
func blockStart(t *Text, n int) bool {
	if n == 1 {
		return true
	}
	prev := strings.TrimRight(string(t.Lines[n-2]), "\r\n")
	return strings.TrimSpace(prev) == "" || t.Page.Code[n-2]
}
