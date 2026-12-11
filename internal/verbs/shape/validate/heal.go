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
	inlineLink = regexp.MustCompile(`!?\[[^\]\n]*\]\(([^)\n]*)\)`)
	definition = regexp.MustCompile(`^( {0,3}\[[^\]\n]+\]:[ \t]*)(<[^>\n]*>|\S+)`)
	scheme     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
)

// healLine rewrites the links of one source line, from the file from to
// the file to. It keeps the line ending. A line in code is not changed.
func (h *Healer) healLine(line []byte, code bool, from, to string) []byte {
	if code {
		return line
	}
	body := strings.TrimRight(string(line), "\r\n")
	ending := string(line)[len(body):]
	mask := codeMask(body)

	var out strings.Builder
	last := 0
	for _, m := range inlineLink.FindAllStringSubmatchIndex(body, -1) {
		if mask[m[0]] || escapedAt(body, m[0]) {
			continue
		}
		dest := body[m[2]:m[3]]
		if nd, ok := healDest(dest, from, to, h); ok {
			out.WriteString(body[last:m[2]])
			out.WriteString(nd)
			last = m[3]
		}
	}
	out.WriteString(body[last:])
	body = out.String()

	// A link reference definition, outside a blockquote or inside one.
	prefix := len(body) - len(markdown.StripQuote(body))
	if m := definition.FindStringSubmatchIndex(body[prefix:]); m != nil {
		dest := body[prefix+m[4] : prefix+m[5]]
		if nd, ok := healDest(dest, from, to, h); ok {
			body = body[:prefix+m[4]] + nd + body[prefix+m[5]:]
		}
	}
	return []byte(body + ending)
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
	p := target
	if i := strings.IndexAny(target, "?#"); i >= 0 {
		p, suffix = target[:i], target[i:]
	}
	if p == "" {
		return "", "", false
	}
	raw := p
	if strings.Contains(p, "%") {
		if u, err := url.PathUnescape(p); err == nil {
			p = u
		}
	}
	resolved := path.Join(path.Dir(from), p)
	if resolved == ".." || strings.HasPrefix(resolved, "../") {
		return "", "", false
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
