package markdown

import (
	"regexp"
	"sort"
	"strings"
)

// CodeBlock is one fenced or indented code block. Start is the 1-based
// line of the opening fence, or of the first indented line. Lines counts
// the content lines: fence lines are not content, and an unclosed fence
// runs to the end of the page.
type CodeBlock struct {
	Start, Lines int
	Fenced       bool
}

// Table is one GFM table. Start is the 1-based line of its header row.
// Rows counts the body rows: the header and delimiter rows are not rows.
type Table struct {
	Start, Rows int
}

// List is one list at one nesting level. Start is the 1-based line of its
// first item. Items counts the items of this list only: a nested list's
// items count toward the nested list. End is the 1-based last non-blank
// line of the list: of its last item, with that item's continuation
// lines, nested lists and fenced code blocks.
type List struct {
	Start, Items, End int
}

var (
	delimiterRow = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(?:\|\s*:?-+:?\s*)*\|?\s*$`)
	itemMarker   = regexp.MustCompile(`^([-+*]|[0-9]{1,9}[.)])([ \t]*)(.*)$`)
)

// CodeBlocks returns the page's code blocks in line order. An indented
// block may hold blank lines; trailing blank lines are not content.
func (p *Page) CodeBlocks() []CodeBlock {
	var out []CodeBlock
	fenced := make([]bool, len(p.Lines))
	for _, b := range p.Fences {
		for i := b.Start - 1; i < b.End; i++ {
			fenced[i] = true
		}
		n := b.End - b.Start - 1
		if !b.Closed {
			n = b.End - b.Start
		}
		out = append(out, CodeBlock{Start: b.Start, Lines: n, Fenced: true})
	}

	indented := func(i int) bool { return p.Code[i] && !fenced[i] }
	for i := frontMatterEnd(p.Lines); i < len(p.Lines); i++ {
		if !indented(i) {
			continue
		}
		start, last := i, i
		for j := i + 1; j < len(p.Lines); j++ {
			if indented(j) {
				last = j
				continue
			}
			if fenced[j] || strings.TrimSpace(p.Lines[j]) != "" {
				break
			}
		}
		out = append(out, CodeBlock{Start: start + 1, Lines: last - start + 1})
		i = last
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

// Tables returns the page's GFM tables in line order. A table is a header
// row with a pipe, then a delimiter row with the same number of cells. The
// body runs while lines hold a pipe; a body row without a pipe ends the
// count early, which can only under-count. Pipes inside code spans do not
// count.
func (p *Page) Tables() []Table {
	var out []Table
	prose := func(i int) string {
		if p.Code[i] {
			return ""
		}
		return StripQuote(p.Prose[i])
	}
	for i := 0; i+1 < len(p.Lines); i++ {
		header, delim := prose(i), prose(i+1)
		if !strings.Contains(header, "|") || !strings.Contains(delim, "|") || !delimiterRow.MatchString(delim) {
			continue
		}
		if cellCount(header) != cellCount(delim) {
			continue
		}
		rows := 0
		j := i + 2
		for ; j < len(p.Lines); j++ {
			row := prose(j)
			if strings.TrimSpace(row) == "" || !strings.Contains(row, "|") {
				break
			}
			rows++
		}
		out = append(out, Table{Start: i + 1, Rows: rows})
		i = j - 1
	}
	return out
}

// OrphanRows returns the 1-based first line of each run of pipe rows that
// is not part of a table. A pipe row starts with "|", after any
// indentation and blockquote markers. A run is orphaned when no table
// header and delimiter row come before it, as when a range cut the rows
// from their header. A reader shows such rows as text. A header row and a
// delimiter row with different cell counts are not a table, so a run that
// starts with them is reported at the header row. Code and HTML comments
// are never examined.
func (p *Page) OrphanRows() []int {
	inTable := make([]bool, len(p.Lines))
	for _, t := range p.Tables() {
		for l := t.Start; l <= t.Start+1+t.Rows && l <= len(p.Lines); l++ {
			inTable[l-1] = true
		}
	}
	comment := p.htmlComments()
	pipeRow := func(i int) bool {
		return !p.Code[i] && !comment[i] && strings.HasPrefix(strings.TrimSpace(StripQuote(p.Prose[i])), "|")
	}
	var out []int
	for i := 0; i < len(p.Lines); i++ {
		if inTable[i] || !pipeRow(i) {
			continue
		}
		out = append(out, i+1)
		for i+1 < len(p.Lines) && !inTable[i+1] && pipeRow(i+1) {
			i++
		}
	}
	return out
}

// htmlComments marks each line that is inside an HTML comment, including
// the lines that open and close it. Code lines are not examined. A comment
// runs over more than one line only when "<!--" starts the line, after
// indentation and blockquote markers, as in a CommonMark HTML block. An
// unclosed "<!--" in the middle of a line is prose. A comment that closes
// on its line is skipped wherever it is. "<!-->" and "<!--->" are closed.
func (p *Page) htmlComments() []bool {
	out := make([]bool, len(p.Lines))
	open := false
	for i, line := range p.Prose {
		if p.Code[i] {
			continue
		}
		rest := line
		blockStart := !open && strings.HasPrefix(strings.TrimLeft(StripQuote(line), " \t"), "<!--")
		if open {
			j := strings.Index(rest, "-->")
			out[i] = true
			if j < 0 {
				continue
			}
			open, rest = false, rest[j+3:]
		}
		for first := true; ; first = false {
			j := strings.Index(rest, "<!--")
			if j < 0 {
				break
			}
			after := rest[j+4:]
			if n := commentEnd(after); n >= 0 {
				out[i], rest = true, after[n:]
				continue
			}
			if first && blockStart {
				open, out[i] = true, true
			}
			break
		}
	}
	return out
}

// commentEnd returns the offset in s, which follows "<!--", just after the
// end of the comment, or -1 when the comment is not closed in s.
func commentEnd(s string) int {
	switch {
	case strings.HasPrefix(s, ">"):
		return 1
	case strings.HasPrefix(s, "->"):
		return 2
	}
	if j := strings.Index(s, "-->"); j >= 0 {
		return j + 3
	}
	return -1
}

// IsDelimiterRow reports whether line is a table delimiter row, such as
// "| --- | :-: |".
func IsDelimiterRow(line string) bool {
	line = StripQuote(line)
	return strings.Contains(line, "|") && delimiterRow.MatchString(line)
}

// CellCount is the number of cells of a table row.
func CellCount(row string) int { return cellCount(StripQuote(row)) }

// cellCount counts the cells of a table row: the unescaped pipes between
// cells, after any leading and trailing pipe.
func cellCount(row string) int {
	row = strings.TrimSpace(row)
	row = strings.TrimPrefix(row, "|")
	if strings.HasSuffix(row, "|") && !strings.HasSuffix(row, `\|`) {
		row = row[:len(row)-1]
	}
	n := 1
	for i := 0; i < len(row); i++ {
		switch row[i] {
		case '\\':
			i++
		case '|':
			n++
		}
	}
	return n
}

// Lists returns the page's lists in order of their first item. The rules
// are a bounded subset of CommonMark:
//   - an item at or past the open item's content column starts a nested
//     list;
//   - an item left of that column, but at or past the parent's content
//     column, is a sibling when it has the same marker (the same bullet,
//     or the same ordered delimiter), and starts a new list otherwise;
//   - after a blank line, a non-item line left of an item's content column
//     ends that list; without a blank line it is a lazy continuation,
//     unless it is a heading, a thematic break or a fence;
//   - an indented code block ends every open list.
func (p *Page) Lists() []List {
	type open struct {
		marker            string
		contentIndent     int
		start, items, end int
	}
	var (
		out       []List
		stack     []open
		prevBlank = true
	)
	closeTop := func() {
		top := stack[len(stack)-1]
		out = append(out, List{Start: top.start, Items: top.items, End: top.end})
		stack = stack[:len(stack)-1]
	}
	closeLeftOf := func(indent int) {
		for len(stack) > 0 && indent < stack[len(stack)-1].contentIndent {
			closeTop()
		}
	}
	// extend makes line the last line of every open list.
	extend := func(line int) {
		for k := range stack {
			stack[k].end = line
		}
	}
	fenceEnd := map[int]int{}
	for _, b := range p.Fences {
		fenceEnd[b.Start] = b.End
	}

	for i := frontMatterEnd(p.Lines); i < len(p.Lines); i++ {
		if end, ok := fenceEnd[i+1]; ok {
			closeLeftOf(indentWidth(StripQuote(p.Lines[i])))
			extend(end)
			i = end - 1
			prevBlank = false
			continue
		}
		if p.Code[i] {
			for len(stack) > 0 {
				closeTop()
			}
			prevBlank = false
			continue
		}
		body := StripQuote(p.Prose[i])
		if strings.TrimSpace(body) == "" {
			prevBlank = true
			continue
		}
		indent := indentWidth(body)
		rest := strings.TrimLeft(body, " \t")

		if marker, content, ok := listItem(indent, rest); ok && !thematicBreak(rest) {
			placed := false
			for len(stack) > 0 {
				top := &stack[len(stack)-1]
				if indent >= top.contentIndent {
					break // nested list
				}
				parentContent := 0
				if len(stack) > 1 {
					parentContent = stack[len(stack)-2].contentIndent
				}
				if indent >= parentContent {
					if top.marker == marker {
						top.items++
						top.contentIndent = content
						placed = true
					} else {
						closeTop()
					}
					break
				}
				closeTop()
			}
			if !placed {
				stack = append(stack, open{marker: marker, contentIndent: content, start: i + 1, items: 1})
			}
			extend(i + 1)
			prevBlank = false
			continue
		}

		if prevBlank || thematicBreak(rest) || atxHeading.MatchString(rest) {
			closeLeftOf(indent)
		}
		extend(i + 1)
		prevBlank = false
	}
	for len(stack) > 0 {
		closeTop()
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

// listItem reports whether rest, found at column indent, starts a list
// item. It returns the marker kind ("-", "+", "*", "." or ")") and the
// column where the item's content starts.
func listItem(indent int, rest string) (marker string, content int, ok bool) {
	m := itemMarker.FindStringSubmatch(rest)
	if m == nil || (m[2] == "" && m[3] != "") {
		return "", 0, false
	}
	marker = m[1]
	if len(marker) > 1 || marker == "." || marker == ")" {
		marker = marker[len(marker)-1:]
	}
	col := indent + len(m[1])
	gap := 0
	for _, c := range m[2] {
		if c == '\t' {
			gap += 4 - (col+gap)%4
		} else {
			gap++
		}
	}
	if m[3] == "" || gap > 4 {
		gap = 1
	}
	return marker, col + gap, true
}

// thematicBreak reports whether rest is three or more of one of -, * or _,
// with optional spaces between them.
func thematicBreak(rest string) bool {
	var ch rune
	n := 0
	for _, c := range rest {
		switch {
		case c == ' ' || c == '\t':
		case (c == '-' || c == '*' || c == '_') && (ch == 0 || c == ch):
			ch = c
			n++
		default:
			return false
		}
	}
	return n >= 3
}
