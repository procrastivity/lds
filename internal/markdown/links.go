package markdown

import (
	"regexp"
	"strings"
	"unicode"
)

// LinkKind says how a link names its destination.
type LinkKind string

const (
	// Inline is [text](target).
	Inline LinkKind = "inline"
	// Reference is [text][label] or [label][], with a definition.
	Reference LinkKind = "reference"
	// Undefined is a full or collapsed reference link whose label has no
	// definition in the page. Target is empty.
	Undefined LinkKind = "undefined"
)

// Link is one link that names a destination the caller may check. Target
// is the destination with any title and angle brackets removed; it still
// holds any #fragment or ?query.
type Link struct {
	Line   int
	Kind   LinkKind
	Label  string // the reference label, for Reference and Undefined
	Target string
}

// Skip codes for link syntax that the scanner recognizes but does not check.
const (
	SkipImage       = "link.image"
	SkipShortcut    = "link.shortcut-reference"
	SkipAutolink    = "link.autolink"
	SkipHTML        = "link.html"
	SkipUnsupported = "link.unsupported"
)

// Skip is one construct the scanner deliberately did not turn into a Link.
type Skip struct {
	Line   int
	Code   string
	Reason string
}

var (
	linkPattern       = regexp.MustCompile(`(!?)\[([^]\n]+)\](?:\(([^)\n]*)\)|\[([^]\n]*)\])`)
	definitionPattern = regexp.MustCompile(`^\s{0,3}\[([^]\n]+)\]:\s*(\S+)`)
	titledTarget      = regexp.MustCompile(`^(\S+)(?:\s+(?:"[^"]*"|'[^']*'|\([^)]*\)))?$`)
	bracketPattern    = regexp.MustCompile(`\[([^]\n]+)\]`)
	autolinkPattern   = regexp.MustCompile(`<(?:[A-Za-z][A-Za-z0-9+.-]{1,31}:[^<>\s]*|[A-Za-z0-9.!#$%&'*+/=?^_{|}~-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+)>`)
	htmlLinkPattern   = regexp.MustCompile(`(?i)<a\s[^>]*\bhref\s*=`)
)

// NormalizeLabel case-folds a reference label and collapses its whitespace.
func NormalizeLabel(label string) string {
	return strings.ToLower(strings.Join(strings.Fields(label), " "))
}

// Definitions returns the page's link reference definitions, keyed by
// normalized label. The first definition of a label wins.
func (p *Page) Definitions() map[string]string {
	defs := map[string]string{}
	for _, line := range p.Prose {
		if m := definitionPattern.FindStringSubmatch(StripQuote(line)); m != nil {
			key := NormalizeLabel(m[1])
			if _, ok := defs[key]; !ok {
				defs[key] = m[2]
			}
		}
	}
	return defs
}

// Links returns the page's inline and reference links outside code, in line
// order, and the link-like constructs it skipped: images, shortcut
// references, autolinks, HTML links and unsupported destinations. An
// escaped "\[" starts no link.
func (p *Page) Links() ([]Link, []Skip) {
	links, skips, _ := p.scanLinks()
	return links, skips
}

// Span is a byte range in one raw line of a page. Line is 1-based, and
// Start and End are offsets in Lines[Line-1].
type Span struct {
	Line, Start, End int
}

// Destinations returns the byte span of each link destination that the
// page accepts: the target of each inline link that Links reports, and the
// target of each link reference definition. A title, an image, a
// destination with "(" and the text of a code block are not in it. A
// destination in a blockquote is.
func (p *Page) Destinations() []Span {
	_, _, spans := p.scanLinks()
	for i, raw := range p.Prose {
		line := StripQuote(raw)
		m := definitionPattern.FindStringSubmatchIndex(line)
		if m == nil {
			continue
		}
		if target, reason := angleTarget(line[m[4]:m[5]]); reason == "" {
			// A definition of a label that is already defined is not
			// used, but its destination is still a destination.
			if sp, ok := p.span(i, len(raw)-len(line), m[4]+strings.Index(line[m[4]:m[5]], target), target); ok {
				spans = append(spans, sp)
			}
		}
	}
	return spans
}

// span maps the target that starts at offset start of the quote-stripped
// prose line i (quote is the length of the stripped marker) to a span of
// the raw line.
func (p *Page) span(i, quote, start int, target string) (Span, bool) {
	_, raw := maskCodeSpans(p.Lines[i])
	a, b := quote+start, quote+start+len(target)
	if b >= len(raw) {
		return Span{}, false
	}
	return Span{Line: i + 1, Start: raw[a], End: raw[b]}, true
}

func (p *Page) scanLinks() ([]Link, []Skip, []Span) {
	var dests []Span
	defs := p.Definitions()
	links := []Link{}
	skips := []Skip{}
	skip := func(line int, code, reason string) {
		skips = append(skips, Skip{Line: line, Code: code, Reason: reason})
	}

	for i, raw := range p.Prose {
		lineNo := i + 1
		line := StripQuote(raw)
		if definitionPattern.MatchString(line) {
			continue
		}
		for range autolinkPattern.FindAllStringIndex(line, -1) {
			skip(lineNo, SkipAutolink, "autolinks are not checked")
		}
		for range htmlLinkPattern.FindAllStringIndex(line, -1) {
			skip(lineNo, SkipHTML, "HTML links are not checked")
		}

		spans := linkPattern.FindAllStringSubmatchIndex(line, -1)
		covered := make([][2]int, 0, len(spans))
		for _, s := range spans {
			if escaped(line, s[0]) {
				continue
			}
			covered = append(covered, [2]int{s[0], s[1]})
			image := s[3] > s[2]
			text := line[s[4]:s[5]]
			if image {
				skip(lineNo, SkipImage, "image targets are not checked")
				continue
			}
			if s[6] >= 0 { // inline: (target)
				target, reason := inlineTarget(line[s[6]:s[7]])
				if reason != "" {
					skip(lineNo, SkipUnsupported, reason)
					continue
				}
				links = append(links, Link{Line: lineNo, Kind: Inline, Target: target})
				dest := line[s[6]:s[7]]
				off := len(dest) - len(strings.TrimLeftFunc(dest, unicode.IsSpace))
				if off < len(dest) && dest[off] == '<' {
					off++
				}
				if sp, ok := p.span(i, len(raw)-len(line), s[6]+off, target); ok {
					dests = append(dests, sp)
				}
				continue
			}
			label := line[s[8]:s[9]]
			if label == "" {
				label = text // collapsed reference: [label][]
			}
			def, ok := defs[NormalizeLabel(label)]
			if !ok {
				links = append(links, Link{Line: lineNo, Kind: Undefined, Label: label})
				continue
			}
			target, reason := angleTarget(def)
			if reason != "" {
				skip(lineNo, SkipUnsupported, reason)
				continue
			}
			links = append(links, Link{Line: lineNo, Kind: Reference, Label: label, Target: target})
		}

		// A shortcut reference is a bare [label] that matches a definition.
		for _, s := range bracketPattern.FindAllStringSubmatchIndex(line, -1) {
			if escaped(line, s[0]) || inside(covered, s[0]) {
				continue
			}
			if s[1] < len(line) && (line[s[1]] == '(' || line[s[1]] == '[' || line[s[1]] == ':') {
				continue
			}
			if _, ok := defs[NormalizeLabel(line[s[2]:s[3]])]; ok {
				skip(lineNo, SkipShortcut, "shortcut reference links are not checked")
			}
		}
	}
	return links, skips, dests
}

// inlineTarget strips an optional title and angle brackets from an inline
// destination. A destination with "(" is unsupported, because the regular
// expression cannot see nested parentheses.
func inlineTarget(dest string) (string, string) {
	dest = strings.TrimSpace(dest)
	parts := titledTarget.FindStringSubmatch(dest)
	if parts == nil {
		if strings.HasPrefix(dest, "<") {
			if end := strings.IndexByte(dest, '>'); end > 0 {
				return angleTarget(dest[:end+1])
			}
		}
		if dest == "" {
			return "", "empty link target"
		}
		return "", "link destination syntax is not supported"
	}
	if strings.Contains(parts[1], "(") {
		return "", "link targets with \"(\" are not supported"
	}
	return angleTarget(parts[1])
}

// angleTarget removes the angle brackets of <target>.
func angleTarget(target string) (string, string) {
	if strings.HasPrefix(target, "<") || strings.HasSuffix(target, ">") {
		if len(target) < 3 || target[0] != '<' || target[len(target)-1] != '>' || strings.ContainsAny(target[1:len(target)-1], "<>") {
			return "", "angle-bracket destination syntax is not supported"
		}
		target = target[1 : len(target)-1]
	}
	if target == "" {
		return "", "empty link target"
	}
	return target, ""
}

// escaped reports whether the bracket at start (after an optional "!") is
// preceded by an odd number of backslashes.
func escaped(line string, start int) bool {
	if line[start] == '!' {
		start++
	}
	n := 0
	for i := start - 1; i >= 0 && line[i] == '\\'; i-- {
		n++
	}
	return n%2 == 1
}

func inside(spans [][2]int, pos int) bool {
	for _, s := range spans {
		if pos >= s[0] && pos < s[1] {
			return true
		}
	}
	return false
}
