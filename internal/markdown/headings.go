package markdown

import (
	"fmt"
	"html"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Heading is one ATX heading outside code.
type Heading struct {
	Line  int
	Level int
	Text  string // the raw heading text, without the #s
	// Anchor is the heading's GitHub anchor, with the -1, -2 suffix of a
	// duplicate.
	Anchor string
}

var (
	closingHashes   = regexp.MustCompile(`(?:^|[ \t]+)#+[ \t]*$`)
	setextUnderline = regexp.MustCompile(`^ {0,3}(?:=+|-+)[ \t]*$`)
	listItemHeading = regexp.MustCompile(`^ {0,3}(?:[-+*]|[0-9]{1,9}[.)])[ \t]+#{1,6}(?:[ \t]|$)`)
	// htmlAnchor finds raw HTML that can create an anchor: an id or name
	// attribute, or an HTML heading. Other HTML (comments, <br>, <details>)
	// does not change the anchor set.
	htmlAnchor = regexp.MustCompile(`(?i)<(?:[a-z][a-z0-9-]*\s[^>]*\b(?:id|name)\s*=|h[1-6][\s>])`)
)

// Headings returns the page's ATX headings with their anchors. When the
// page holds a construct that the subset cannot index with certainty, it
// returns a non-empty reason, and the caller must not trust the headings
// for anchor checks. The constructs are:
//   - a Setext heading (a paragraph line underlined with = or -);
//   - a heading in a list item, or an indented heading in a list;
//   - raw HTML that can define an anchor (an id or name attribute, or an
//     <h1>-<h6> tag).
//
// Headings in blockquotes are indexed: GitHub gives them anchors too.
func (p *Page) Headings() ([]Heading, string) {
	headings := []Heading{}
	used := map[string]int{}
	prevPara := false // the previous line is a plain paragraph line
	for i, line := range p.Lines {
		if p.Code[i] {
			prevPara = false
			continue
		}
		body := StripQuote(line)
		trimmed := strings.TrimSpace(body)
		if htmlAnchor.MatchString(WithoutCodeSpans(body)) {
			return nil, fmt.Sprintf("line %d: raw HTML can define anchors", i+1)
		}
		if listItemHeading.MatchString(body) {
			return nil, fmt.Sprintf("line %d: a heading in a list item is outside the supported subset", i+1)
		}
		if setextUnderline.MatchString(body) && prevPara {
			return nil, fmt.Sprintf("line %d: Setext headings are outside the supported subset", i+1)
		}
		m := atxHeading.FindStringSubmatch(body)
		if m == nil {
			if indentWidth(body) >= 4 && atxHeading.MatchString(strings.TrimLeft(body, " \t")) {
				return nil, fmt.Sprintf("line %d: an indented heading is outside the supported subset", i+1)
			}
			prevPara = trimmed != "" && !listMarker.MatchString(body) &&
				!strings.HasPrefix(trimmed, "|") && !strings.HasPrefix(trimmed, "<")
			continue
		}
		prevPara = false
		text := strings.TrimSpace(closingHashes.ReplaceAllString(m[2], ""))
		base := Slug(text)
		anchor := base
		if n, seen := used[base]; seen {
			for {
				n++
				anchor = fmt.Sprintf("%s-%d", base, n)
				if _, taken := used[anchor]; !taken {
					break
				}
			}
			used[base] = n
		}
		used[anchor] = 0
		headings = append(headings, Heading{Line: i + 1, Level: len(m[1]), Text: text, Anchor: anchor})
	}
	return headings, ""
}

// SetextUnderlines returns the 1-based lines, in order, that underline a
// Setext heading outside code: a line of = or - right after a plain
// paragraph line. It finds the Setext headings that Headings gives up on,
// by the same rule, and does not give up on any other construct.
func (p *Page) SetextUnderlines() []int {
	var lines []int
	prevPara := false
	for i, line := range p.Lines {
		if p.Code[i] {
			prevPara = false
			continue
		}
		body := StripQuote(line)
		switch {
		case setextUnderline.MatchString(body) && prevPara:
			lines = append(lines, i+1)
			prevPara = false
		case atxHeading.MatchString(body):
			prevPara = false
		default:
			trimmed := strings.TrimSpace(body)
			prevPara = trimmed != "" && !listMarker.MatchString(body) &&
				!strings.HasPrefix(trimmed, "|") && !strings.HasPrefix(trimmed, "<")
		}
	}
	return lines
}

// Anchors returns the set of heading anchors in the page, or a non-empty
// reason when the set is uncertain (see Headings).
func (p *Page) Anchors() (map[string]bool, string) {
	headings, reason := p.Headings()
	if reason != "" {
		return nil, reason
	}
	set := make(map[string]bool, len(headings))
	for _, h := range headings {
		set[h.Anchor] = true
	}
	return set, ""
}

// Slug returns the GitHub anchor for heading text, as github-slugger makes
// it from the rendered heading:
//  1. Render the inline Markdown to plain text: code spans keep their
//     content, links keep their text, images, HTML tags and emphasis
//     underscores are dropped, backslash escapes and entities become their
//     character.
//  2. Lowercase it.
//  3. Keep Unicode letters, marks, decimal and letter numbers, connector
//     punctuation (such as "_"), spaces and "-"; drop everything else.
//  4. Change each space to "-".
//
// So "Diátaxis" gives "diátaxis", "API `read_file`!" gives "api-read_file",
// and "*Run*" gives "run". Duplicate numbering is the caller's job.
func Slug(text string) string {
	atoms := dropEmphasisUnderscores(plainText(text))
	var b strings.Builder
	for _, a := range atoms {
		r := unicode.ToLower(a.r)
		switch {
		case r == ' ' || r == '-':
			if r == ' ' {
				r = '-'
			}
			b.WriteRune(r)
		case unicode.IsLetter(r), unicode.IsMark(r), unicode.In(r, unicode.Nd, unicode.Nl, unicode.Pc):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// atom is one rendered character. literal is true for a character from a
// code span, an escape or an entity, which can never be an emphasis
// delimiter.
type atom struct {
	r       rune
	literal bool
}

var (
	inlineImage = regexp.MustCompile(`^!\[[^\]\n]*\](?:\([^)\n]*\)|\[[^\]\n]*\])?`)
	inlineLink  = regexp.MustCompile(`^\[([^\]\n]*)\](?:\([^)\n]*\)|\[[^\]\n]*\])`)
	htmlTag     = regexp.MustCompile(`^(?:<!--.*?-->|</?[A-Za-z][A-Za-z0-9-]*(?:\s[^<>]*)?/?>)`)
	entity      = regexp.MustCompile(`^&(?:#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6}|[A-Za-z][A-Za-z0-9]{1,31});`)
)

// plainText renders heading text to its characters (see Slug, step 1).
func plainText(s string) []atom {
	var out []atom
	for i := 0; i < len(s); {
		rest := s[i:]
		switch s[i] {
		case '\\':
			if i+1 < len(s) && isASCIIPunct(s[i+1]) {
				out = append(out, atom{rune(s[i+1]), true})
				i += 2
				continue
			}
		case '`':
			end := i
			for end < len(s) && s[end] == '`' {
				end++
			}
			if closing := closingRun(s, end, end-i); closing >= 0 {
				content := s[end : closing-(end-i)]
				if len(content) >= 2 && content[0] == ' ' && content[len(content)-1] == ' ' && strings.TrimSpace(content) != "" {
					content = content[1 : len(content)-1]
				}
				for _, r := range content {
					out = append(out, atom{r, true})
				}
				i = closing
				continue
			}
			for ; i < end; i++ {
				out = append(out, atom{'`', false})
			}
			continue
		case '!':
			if m := inlineImage.FindString(rest); m != "" {
				i += len(m)
				continue
			}
		case '[':
			if m := inlineLink.FindStringSubmatch(rest); m != nil {
				out = append(out, plainText(m[1])...)
				i += len(m[0])
				continue
			}
		case '<':
			if m := htmlTag.FindString(rest); m != "" {
				i += len(m)
				continue
			}
		case '&':
			if m := entity.FindString(rest); m != "" {
				for _, r := range html.UnescapeString(m) {
					out = append(out, atom{r, true})
				}
				i += len(m)
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(rest)
		out = append(out, atom{r, false})
		i += size
	}
	return out
}

// dropEmphasisUnderscores removes "_" runs that open and close emphasis.
// An intraword underscore (snake_case) is never a delimiter, and an
// unpaired run stays as text.
func dropEmphasisUnderscores(atoms []atom) []atom {
	type run struct{ start, end int }
	var stack []run
	drop := make([]bool, len(atoms))
	for i := 0; i < len(atoms); {
		if atoms[i].r != '_' || atoms[i].literal {
			i++
			continue
		}
		j := i
		for j < len(atoms) && atoms[j].r == '_' && !atoms[j].literal {
			j++
		}
		before, after := rune(' '), rune(' ')
		if i > 0 {
			before = atoms[i-1].r
		}
		if j < len(atoms) {
			after = atoms[j].r
		}
		intraword := isAlnum(before) && isAlnum(after)
		canOpen := !intraword && !unicode.IsSpace(after)
		canClose := !intraword && !unicode.IsSpace(before)
		switch {
		case canClose && len(stack) > 0:
			o := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for k := o.start; k < o.end; k++ {
				drop[k] = true
			}
			for k := i; k < j; k++ {
				drop[k] = true
			}
		case canOpen:
			stack = append(stack, run{i, j})
		}
		i = j
	}
	out := atoms[:0:0]
	for i, a := range atoms {
		if !drop[i] {
			out = append(out, a)
		}
	}
	return out
}

func isAlnum(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func isASCIIPunct(c byte) bool {
	return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0
}

// FirstH1 returns the raw text of the page's first level-1 ATX heading
// outside code and outside a blockquote, without its closing hashes, and
// false when the page has none. Unlike Headings, it does not give up on
// constructs outside the subset: a Setext title is not found, and the
// caller falls back to another title.
func (p *Page) FirstH1() (string, bool) {
	for i, line := range p.Lines {
		if p.Code[i] {
			continue
		}
		m := atxHeading.FindStringSubmatch(line)
		if m == nil || len(m[1]) != 1 {
			continue
		}
		return strings.TrimSpace(closingHashes.ReplaceAllString(m[2], "")), true
	}
	return "", false
}

// ATXHeading returns the level and the raw text, without closing hashes,
// of line n (1-based) when that line is an ATX heading outside code and
// outside a blockquote. ok is false for any other line, and for an n
// outside the page.
func (p *Page) ATXHeading(n int) (level int, text string, ok bool) {
	if n < 1 || n > len(p.Lines) || p.Code[n-1] {
		return 0, "", false
	}
	m := atxHeading.FindStringSubmatch(p.Lines[n-1])
	if m == nil {
		return 0, "", false
	}
	return len(m[1]), strings.TrimSpace(closingHashes.ReplaceAllString(m[2], "")), true
}
