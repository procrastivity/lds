package surveyverb

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
)

// citations finds, in content, each line that names one of the paths. A
// path is named when its text is in the line and the character before it
// is not a part of a longer path. A leading "./" is not a part of a
// longer path. byExt groups the paths by their lowercase extension. It returns the line numbers for each path. A file that
// holds a NUL byte has none.
func citations(content []byte, byExt map[string][]string) map[string][]int {
	if bytes.IndexByte(content, 0) >= 0 {
		return nil
	}
	var out map[string][]int
	lineNo, lineStart := 1, 0
	for i := 0; i <= len(content); i++ {
		if i < len(content) && content[i] != '\n' {
			continue
		}
		line := content[lineStart:i]
		for _, p := range candidates(line, byExt) {
			if out == nil {
				out = map[string][]int{}
			}
			if !slices.Contains(out[p], lineNo) {
				out[p] = append(out[p], lineNo)
			}
		}
		lineNo++
		lineStart = i + 1
	}
	return out
}

// candidates returns the paths that line names. The fast test is that the
// line holds a dot and an extension that one of the paths ends with.
func candidates(line []byte, byExt map[string][]string) []string {
	if bytes.IndexByte(line, '.') < 0 {
		return nil
	}
	lower := bytes.ToLower(line)
	var found []string
	for ext, ps := range byExt {
		if !bytes.Contains(lower, []byte(ext)) {
			continue
		}
		for _, p := range ps {
			if namesPath(line, p) {
				found = append(found, p)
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
		if boundary(line, i) {
			return true
		}
		from = i + 1
	}
}

// boundary reports whether the text at i starts a path: the character
// before is not a path character, or the two before are "./" and that
// does not follow a path character.
func boundary(line []byte, i int) bool {
	if i == 0 {
		return true
	}
	if !pathChar(line[i-1]) {
		return true
	}
	if line[i-1] == '/' && i >= 2 && line[i-2] == '.' {
		return i == 2 || !pathChar(line[i-3])
	}
	return false
}

func pathChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
		c == '_' || c == '-' || c == '.' || c == '/'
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
