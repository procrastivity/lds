package surveyverb

import (
	"bytes"
	"fmt"
	"path"
	"slices"
	"strings"
)

// needle is a text that cites a Markdown file: the path of the file, as
// the citing file writes it.
type needle struct {
	text string
	path string
}

// needlesFor returns, for a citing file in dir, the texts that name each
// Markdown file, grouped by the lowercase extension of the text. A file
// names a Markdown file by its path from the root, and by its path from
// the folder of the citing file when the Markdown file is below that
// folder.
func needlesFor(dir string, md []string) map[string][]needle {
	out := map[string][]needle{}
	for _, p := range md {
		ext := strings.ToLower(path.Ext(p))
		out[ext] = append(out[ext], needle{p, p})
		if dir != "." && strings.HasPrefix(p, dir+"/") {
			out[ext] = append(out[ext], needle{p[len(dir)+1:], p})
		}
	}
	return out
}

// citations finds, in content, each line that names a Markdown file. A
// needle is named when its text is in the line, the character before it
// does not continue a longer path, and the character after it does not
// either. A path that starts with "./" counts. It returns the line
// numbers for each path. A file that holds a NUL byte has none.
func citations(content []byte, byExt map[string][]needle) map[string][]int {
	if bytes.IndexByte(content, 0) >= 0 {
		return nil
	}
	var out map[string][]int
	add := func(p string, line int) {
		if out == nil {
			out = map[string][]int{}
		}
		if !slices.Contains(out[p], line) {
			out[p] = append(out[p], line)
		}
	}
	lineNo, lineStart := 1, 0
	for i := 0; i <= len(content); i++ {
		if i < len(content) && content[i] != '\n' {
			continue
		}
		line := content[lineStart:i]
		for _, p := range candidates(line, byExt) {
			add(p, lineNo)
		}
		lineNo++
		lineStart = i + 1
	}
	return out
}

// candidates returns the paths that line names. The fast test is that the
// line holds a dot and an extension that one of the needles ends with.
func candidates(line []byte, byExt map[string][]needle) []string {
	if bytes.IndexByte(line, '.') < 0 {
		return nil
	}
	lower := bytes.ToLower(line)
	var found []string
	for ext, ns := range byExt {
		if !bytes.Contains(lower, []byte(ext)) {
			continue
		}
		for _, n := range ns {
			if namesPath(line, n.text) && !slices.Contains(found, n.path) {
				found = append(found, n.path)
			}
		}
	}
	return found
}

func namesPath(line []byte, p string) bool {
	needle := []byte(p)
	for from := 0; ; {
		i := bytes.Index(line[from:], needle)
		if i < 0 {
			return false
		}
		i += from
		if startBoundary(line, i) && endBoundary(line, i+len(needle)) {
			return true
		}
		from = i + 1
	}
}

// startBoundary reports whether the text at i starts a path: the
// character before is not a path character, or the two before are "./"
// and that does not follow a path character.
func startBoundary(line []byte, i int) bool {
	if i == 0 || !pathChar(line[i-1]) {
		return true
	}
	if line[i-1] == '/' && i >= 2 && line[i-2] == '.' {
		return i == 2 || !pathChar(line[i-3])
	}
	return false
}

// endBoundary reports whether a path ends before j: the next character
// is not a path character. A dot that ends a sentence does not continue
// the path.
func endBoundary(line []byte, j int) bool {
	if j >= len(line) {
		return true
	}
	if line[j] == '.' {
		return j+1 >= len(line) || !alnum(line[j+1])
	}
	return !pathChar(line[j])
}

func alnum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func pathChar(c byte) bool {
	return alnum(c) || c == '_' || c == '-' || c == '.' || c == '/'
}

// embedCitations reads the //go:embed directives of a Go file in dir. It
// returns, for each Markdown file that a pattern embeds, the lines of
// the directives. md holds the Markdown paths below dir.
func embedCitations(content []byte, dir string, md []string) map[string][]int {
	if !bytes.Contains(content, []byte("//go:embed")) {
		return nil
	}
	var out map[string][]int
	for n, line := range strings.Split(string(content), "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "//go:embed")
		if !ok || (rest != "" && rest[0] != ' ' && rest[0] != '\t') {
			continue
		}
		for _, pat := range embedPatterns(rest) {
			for _, p := range md {
				rel := p
				if dir != "." {
					rel = strings.TrimPrefix(p, dir+"/")
				}
				if embeds(pat, rel) {
					if out == nil {
						out = map[string][]int{}
					}
					if !slices.Contains(out[p], n+1) {
						out[p] = append(out[p], n+1)
					}
				}
			}
		}
	}
	return out
}

// embedPatterns splits the argument of a //go:embed directive into its
// patterns. A pattern can be in double quotes or back quotes.
func embedPatterns(s string) []string {
	var out []string
	for s = strings.TrimSpace(s); s != ""; s = strings.TrimSpace(s) {
		var pat string
		switch s[0] {
		case '"', '`':
			end := strings.IndexByte(s[1:], s[0])
			if end < 0 {
				return out
			}
			pat, s = s[1:1+end], s[end+2:]
		default:
			end := strings.IndexAny(s, " \t")
			if end < 0 {
				end = len(s)
			}
			pat, s = s[:end], s[end:]
		}
		out = append(out, pat)
	}
	return out
}

// embeds reports whether the embed pattern takes the file rel, a path
// from the package folder. A pattern that matches a folder takes the files
// below it, except the names that start with "." or "_" unless the
// pattern has the all: prefix.
func embeds(pattern, rel string) bool {
	all := false
	if p, ok := strings.CutPrefix(pattern, "all:"); ok {
		pattern, all = p, true
	}
	parts := strings.Split(rel, "/")
	for i := range parts {
		ok, err := path.Match(pattern, strings.Join(parts[:i+1], "/"))
		if err != nil || !ok {
			continue
		}
		if all {
			return true
		}
		hidden := false
		for _, part := range parts[i+1:] {
			if strings.HasPrefix(part, ".") || strings.HasPrefix(part, "_") {
				hidden = true
			}
		}
		if !hidden {
			return true
		}
	}
	return false
}

// citedBy formats the citations of one file as sorted "path:line" text.
func citedBy(by map[string][]int) []string {
	var out []string
	for file, lines := range by {
		for _, l := range lines {
			out = append(out, fmt.Sprintf("%s:%d", file, l))
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		fa, la := splitCite(a)
		fb, lb := splitCite(b)
		if c := strings.Compare(fa, fb); c != 0 {
			return c
		}
		return la - lb
	})
	return out
}

func splitCite(s string) (string, int) {
	i := strings.LastIndexByte(s, ':')
	n := 0
	fmt.Sscanf(s[i+1:], "%d", &n) //nolint:errcheck // the text is ours
	return s[:i], n
}
