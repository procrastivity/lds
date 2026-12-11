package validate

import (
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/procrastivity/lds/internal/markdown"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/shape"
	"github.com/procrastivity/lds/internal/templates"
)

// Healer rewrites the relative links of a page that moves whole into an
// other/ folder, so that each link keeps its target. This is the one
// change that Compose makes to the bytes of a range besides the title and
// the heading shift (ADR-0004, amendment of 2026-12-11).
type Healer struct {
	// InOther reports whether a target path is in an other/ folder.
	InOther func(to string) bool
	// Moved maps each source file that one whole-file entry moves to the
	// target of that entry.
	Moved map[string]string
}

// NewHealer builds the Healer of a shape manifest. A source that more than
// one entry covers is not in Moved, because its new path is not clear.
func NewHealer(m *shape.Manifest, texts map[string]*Text, inOther func(string) bool) *Healer {
	h := &Healer{InOther: inOther, Moved: map[string]string{}}
	seen := map[string]int{}
	for _, e := range m.Entries {
		for _, s := range e.From {
			seen[s.File]++
		}
	}
	for _, e := range m.Entries {
		if file, ok := wholeFile(e, texts); ok && seen[file] == 1 {
			h.Moved[file] = path.Clean(e.To)
		}
	}
	return h
}

// wholeFile reports whether e moves one source file whole, with no title,
// and names the file.
func wholeFile(e shape.Entry, texts map[string]*Text) (string, bool) {
	if len(e.From) != 1 || e.Title != "" {
		return "", false
	}
	s := e.From[0]
	t := texts[s.File]
	if t == nil || s.Lines.Start != 1 || s.Lines.End != len(t.Lines) {
		return "", false
	}
	return s.File, true
}

var (
	// inlineLink matches [text](dest), and ![alt](dest). The text may hold
	// one level of brackets, as in [a [b] c](dest).
	inlineLink = regexp.MustCompile(`!?\[((?:[^\[\]\n]|\[[^\[\]\n]*\])*)\]\(([^)\n]*)\)`)
	// definition matches a whole link reference definition: the label, the
	// destination, an optional title, and nothing else. A title on the
	// next line is not matched, so such a definition stays as it is.
	definition = regexp.MustCompile(`^( {0,3}\[([^\]\n]+)\]:[ \t]*)(<[^>\n]*>|[^\s<]\S*)(?:[ \t]+(?:"[^"]*"|'[^']*'|\([^)]*\)))?[ \t]*$`)
	// titleTail is what may follow a link destination: nothing, or a title.
	titleTail = regexp.MustCompile(`^(?:[ \t]+(?:"[^"]*"|'[^']*'|\([^)]*\)))?[ \t]*$`)
	// innerLink is a link, not an image, in link text.
	innerLink = regexp.MustCompile(`(?:^|[^!])\[[^\]\n]*\]\(`)
	scheme    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
	// htmlBlock is the start of a CommonMark HTML block of the block tags
	// that lds knows. The block runs to the next blank line.
	htmlBlock = regexp.MustCompile(`(?i)^ {0,3}</?(?:address|article|aside|blockquote|center|details|div|dl|fieldset|figure|footer|form|h[1-6]|header|hr|li|main|nav|ol|p|pre|script|section|style|summary|table|tbody|td|th|thead|tr|ul)(?:[\s/>]|$)`)
)

// healState is what healLine remembers from one line to the next.
type healState struct {
	comment bool // inside an HTML comment that spans lines
	html    bool // inside an HTML block
	// def is true when the line before was a real link reference
	// definition that started a block, so that the next definition can
	// follow it.
	def bool
}

// healLine rewrites the links of one source line, from the file from to
// the file to. It keeps the line ending. A line in code, in an HTML
// comment or in an HTML block is not changed. blockStart tells that the
// line starts a block, as the first line or after a blank line or code. A
// link reference definition rewrites only at a block start, or right after
// another real definition, because a definition cannot interrupt a
// paragraph.
func (h *Healer) healLine(line []byte, code, blockStart bool, from, to string, st *healState) []byte {
	defBefore := st.def
	st.def = false
	if code {
		return line
	}
	body := strings.TrimRight(string(line), "\r\n")
	ending := string(line)[len(body):]
	if st.html {
		if strings.TrimSpace(body) == "" {
			st.html = false
		}
		return line
	}
	mask := lineMask(body, st)
	if !st.comment && htmlBlock.MatchString(body) && !mask[0] {
		st.html = true
		return line
	}

	out := h.healInline(body, 0, len(body), mask, from, to)

	// A link reference definition. It is a block start, and its label is
	// not a footnote.
	prefix := len(out) - len(markdown.StripQuote(out))
	if m := definition.FindStringSubmatchIndex(out[prefix:]); m != nil && (blockStart || defBefore) && !mask[prefix] && !strings.HasPrefix(out[prefix+m[4]:prefix+m[5]], "^") {
		st.def = true
		dest := out[prefix+m[6] : prefix+m[7]]
		if nd, ok := healDest(dest, from, to, h); ok {
			out = out[:prefix+m[6]] + nd + out[prefix+m[7]:]
		}
	}
	return []byte(out + ending)
}

// healInline rewrites the inline links in body[lo:hi], and the links inside
// their text, such as the image in [![b](img.png)](b.md). The mask marks
// the bytes that no link may start in. Offsets of body stay valid for the
// mask because healInline works on the original body and builds the result
// as it goes.
func (h *Healer) healInline(body string, lo, hi int, mask []bool, from, to string) string {
	var out strings.Builder
	last := lo
	for _, m := range inlineLink.FindAllStringSubmatchIndex(body[lo:hi], -1) {
		for i := range m {
			if m[i] >= 0 {
				m[i] += lo
			}
		}
		if mask[m[0]] || escapedAt(body, m[0]) {
			continue
		}
		out.WriteString(body[last:m[2]])
		out.WriteString(h.healInline(body, m[2], m[3], mask, from, to))
		out.WriteString(body[m[3]:m[4]])
		dest := body[m[4]:m[5]]
		// A link cannot hold a link, so the outer one is not a link.
		if !innerLink.MatchString(body[m[2]:m[3]]) {
			if nd, ok := healDest(dest, from, to, h); ok {
				dest = nd
			}
		}
		out.WriteString(dest)
		last = m[5]
	}
	out.WriteString(body[last:hi])
	return out.String()
}

// healDest rewrites the destination part of a link: the target, and an
// optional title after it. ok is false when nothing changes.
func healDest(dest, from, to string, h *Healer) (string, bool) {
	lead := dest[:len(dest)-len(strings.TrimLeft(dest, " \t"))]
	rest := dest[len(lead):]
	var target, tail string
	angle := strings.HasPrefix(rest, "<")
	switch {
	case angle:
		end := strings.IndexByte(rest, '>')
		if end < 0 {
			return dest, false
		}
		target, tail = rest[1:end], rest[end+1:]
	default:
		end := strings.IndexAny(rest, " \t")
		if end < 0 {
			end = len(rest)
		}
		target, tail = rest[:end], rest[end:]
		if strings.Contains(target, "(") {
			return dest, false
		}
	}
	// CommonMark allows only a title after the destination. Anything else
	// means that the brackets are prose, not a link.
	if !titleTail.MatchString(tail) {
		return dest, false
	}
	nt, suffix, ok := h.retarget(target, from, to)
	if !ok {
		return dest, false
	}
	if angle {
		nt = "<" + nt + suffix + ">"
	} else {
		nt = templates.Dest(nt) + suffix
	}
	return lead + nt + tail, true
}

// retarget returns the target as it must read from the file to, so that it
// names what it named from the file from. ok is false for a target that
// stays, and suffix is its #fragment or ?query: empty, a pure #anchor, a URL, an absolute path, or a path above
// the project root.
func (h *Healer) retarget(target, from, to string) (rel, suffix string, ok bool) {
	if target == "" || target[0] == '#' || target[0] == '/' || scheme.MatchString(target) {
		return "", "", false
	}
	if strings.Contains(target, `\`) {
		return "", "", false
	}
	p := target
	if i := strings.IndexAny(target, "?#"); i >= 0 {
		p, suffix = target[:i], target[i:]
	}
	if p == "" {
		return "", "", false
	}
	raw := p
	if strings.Contains(p, "%") {
		// Decode each segment. A segment that decodes to a separator,
		// such as %2F, changes meaning when it is plain, so the link stays.
		segs := strings.Split(p, "/")
		for i, seg := range segs {
			u, err := url.PathUnescape(seg)
			if err != nil || strings.ContainsAny(u, `/\`) {
				return "", "", false
			}
			segs[i] = u
		}
		p = strings.Join(segs, "/")
	}
	resolved := path.Join(path.Dir(from), p)
	if resolved == ".." || strings.HasPrefix(resolved, "../") {
		// The target is outside the project. Keep that target: climb from
		// the new folder to the root, then follow the same outside path.
		rel = path.Clean(strings.Repeat("../", strings.Count(path.Dir(to), "/")+1) + resolved)
		if strings.HasSuffix(p, "/") {
			rel += "/"
		}
		if rel == raw {
			return "", "", false
		}
		return rel, suffix, true
	}
	dest := resolved
	if n, ok := h.Moved[resolved]; ok {
		dest = n
	}
	rel = scaffold.RelDir(path.Dir(to), dest)
	if strings.HasSuffix(p, "/") && !strings.HasSuffix(rel, "/") {
		rel += "/"
	}
	if rel == raw {
		return "", "", false
	}
	return rel, suffix, true
}

// lineMask marks each byte of line that is inside an inline code span or
// an HTML comment. It tracks a comment that spans lines in st.
func lineMask(line string, st *healState) []bool {
	mask := codeMask(line)
	// find returns the index of the first sub in line from from, outside
	// a code span, or -1.
	find := func(sub string, from int) int {
		for from <= len(line) {
			k := strings.Index(line[from:], sub)
			if k < 0 {
				return -1
			}
			if !mask[from+k] {
				return from + k
			}
			from += k + 1
		}
		return -1
	}
	fill := func(lo, hi int) {
		for x := lo; x < hi && x < len(mask); x++ {
			mask[x] = true
		}
	}
	i := 0
	if st.comment {
		j := find("-->", 0)
		if j < 0 {
			fill(0, len(line))
			return mask
		}
		fill(0, j+3)
		st.comment = false
		i = j + 3
	}
	for {
		start := find("<!--", i)
		if start < 0 {
			return mask
		}
		j := find("-->", start+4)
		if j < 0 {
			fill(start, len(line))
			st.comment = true
			return mask
		}
		fill(start, j+3)
		i = j + 3
	}
}

// codeMask marks each byte of line that is inside an inline code span.
func codeMask(line string) []bool {
	mask := make([]bool, len(line)+1)
	for i := 0; i < len(line); {
		if line[i] != '`' {
			i++
			continue
		}
		run := 0
		for i+run < len(line) && line[i+run] == '`' {
			run++
		}
		end := -1
		for j := i + run; j < len(line); {
			if line[j] != '`' {
				j++
				continue
			}
			n := 0
			for j+n < len(line) && line[j+n] == '`' {
				n++
			}
			if n == run {
				end = j + n
				break
			}
			j += n
		}
		if end < 0 {
			i += run
			continue
		}
		for k := i; k < end; k++ {
			mask[k] = true
		}
		i = end
	}
	return mask
}

// escapedAt reports whether the "[" of the link at start has an odd number
// of backslashes before it. A "!" belongs to the link.
func escapedAt(line string, start int) bool {
	if line[start] == '!' {
		start++
	}
	n := 0
	for i := start - 1; i >= 0 && line[i] == '\\'; i-- {
		n++
	}
	return n%2 == 1
}
