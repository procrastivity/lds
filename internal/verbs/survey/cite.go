package surveyverb

import (
	"bytes"
	"fmt"
	"path"
	"slices"
	"strings"
)

// needle is a text that cites Markdown files: the path of a file as the
// citing file writes it, its base name, or a folder path. A folder needle
// cites each file below the folder, so it holds several paths.
type needle struct {
	text  string
	paths []string
	// base marks a base-name needle. A path separator may come before it,
	// and a citing test file does not count it.
	base bool
}

// needleSet holds the needles for the citing files of one folder.
type needleSet struct {
	// byExt groups the file and base-name needles by the lowercase
	// extension of the text.
	byExt map[string][]needle
	// folders holds the folder needles.
	folders []needle
}

// genericStems are file stems that many folders hold. A base name with one
// of these stems is too common to count as a citation.
var genericStems = map[string]bool{
	"readme": true, "index": true, "changelog": true, "contributing": true,
	"license": true, "notes": true, "todo": true, "history": true,
	"authors": true, "security": true,
}

// minStem is the shortest file stem that counts as a base-name citation.
const minStem = 5

// distinctBase returns the base names of md that identify one file: no
// other Markdown file has the same name (any case), the stem has at least
// minStem characters, and the stem is not generic.
func distinctBase(md []string) map[string]string {
	count := map[string]int{}
	for _, p := range md {
		count[strings.ToLower(path.Base(p))]++
	}
	out := map[string]string{}
	for _, p := range md {
		b := path.Base(p)
		stem := strings.ToLower(strings.TrimSuffix(b, path.Ext(b)))
		if count[strings.ToLower(b)] == 1 && len(stem) >= minStem && !genericStems[stem] {
			out[p] = b
		}
	}
	return out
}

// needlesFor returns, for a citing file in dir, the texts that name a
// Markdown file. md lists the files that a full path can name. cite lists
// the files that a base name or a folder can name. A file
// names a Markdown file by its path from the root, and by its path from
// the folder of the citing file when the Markdown file is below that
// folder. It also names a file by the base name, for each file in bases,
// and a folder by its path: the folder cites each file below it. A
// folder that has one segment counts only with a "/" after it, as in
// "docs/". self is the citing file, which no needle names.
func needlesFor(dir, self string, md, cite []string, bases map[string]string) *needleSet {
	set := &needleSet{byExt: map[string][]needle{}}
	folders, local := map[string][]string{}, map[string][]string{}
	for _, p := range md {
		if p == self {
			continue
		}
		ext := strings.ToLower(path.Ext(p))
		set.byExt[ext] = append(set.byExt[ext], needle{text: p, paths: []string{p}})
		if dir != "." && strings.HasPrefix(p, dir+"/") {
			set.byExt[ext] = append(set.byExt[ext], needle{text: p[len(dir)+1:], paths: []string{p}})
		}
	}
	for _, p := range cite {
		if p == self {
			continue
		}
		ext := strings.ToLower(path.Ext(p))
		if b, ok := bases[p]; ok {
			set.byExt[ext] = append(set.byExt[ext], needle{text: b, paths: []string{p}, base: true})
		}
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			if dir != "." && strings.HasPrefix(d, dir+"/") {
				local[d[len(dir)+1:]] = append(local[d[len(dir)+1:]], p)
			}
			folders[d] = append(folders[d], p)
		}
	}
	// A folder path that fits below the citing file's own folder names that
	// folder, not the one of the same text at the root.
	for d, ps := range local {
		folders[d] = ps
	}
	for d, ps := range folders {
		set.folders = append(set.folders, needle{text: d, paths: ps})
	}
	slices.SortFunc(set.folders, func(a, b needle) int { return strings.Compare(a.text, b.text) })
	return set
}

// citations finds, in content, each line that names a Markdown file. A
// needle is named when its text is in the line, the character before it
// does not continue a longer path, and the character after it does not
// either. A path that starts with "./" counts. A base name may follow a
// "/". A folder cites each file below it. It returns the line numbers for
// each path. A file that holds a NUL byte has none. inTest tells that the
// citing file is a test file: it cites no file by base name.
func citations(content []byte, set *needleSet, inTest bool) map[string][]int {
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
		for _, p := range candidates(line, set, inTest) {
			add(p, lineNo)
		}
		lineNo++
		lineStart = i + 1
	}
	return out
}

// candidates returns the paths that line names. The fast test is that the
// line holds a dot and an extension that one of the needles ends with.
func candidates(line []byte, set *needleSet, inTest bool) []string {
	var found []string
	addAll := func(ps []string) {
		for _, p := range ps {
			if !slices.Contains(found, p) {
				found = append(found, p)
			}
		}
	}
	if bytes.IndexByte(line, '/') >= 0 {
		for _, n := range set.folders {
			if namesFolder(line, n.text) {
				addAll(n.paths)
			}
		}
	}
	if bytes.IndexByte(line, '.') < 0 {
		return found
	}
	lower := bytes.ToLower(line)
	for ext, ns := range set.byExt {
		if !bytes.Contains(lower, []byte(ext)) {
			continue
		}
		for _, n := range ns {
			if n.base {
				if !inTest && namesBase(line, n.text) {
					addAll(n.paths)
				}
			} else if namesPath(line, n.text) {
				addAll(n.paths)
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

// namesBase reports whether line holds the base name b as a token: the
// character before it is not a letter, a digit, "_", "-" or ".", and the
// character after it does not continue a path. A "/" before it is fine,
// because a stale folder in front of the name still cites the file.
func namesBase(line []byte, b string) bool {
	needle := []byte(b)
	for from := 0; ; {
		i := bytes.Index(line[from:], needle)
		if i < 0 {
			return false
		}
		i += from
		before := i == 0 || (!alnum(line[i-1]) && line[i-1] != '_' && line[i-1] != '-' && line[i-1] != '.')
		if before && endBoundary(line, i+len(needle)) {
			return true
		}
		from = i + 1
	}
}

// namesFolder reports whether line holds the folder path d. It starts a
// token, as a file path does. It ends there, or with a "/" that no path
// character follows, as in "docs/x/" and "docs/x/**". A "/" that a name
// or a single "*" follows is a path or a pattern of files, which a file
// needle or an embed pattern handles. A folder with one segment counts
// only with the "/" after it.
func namesFolder(line []byte, d string) bool {
	needle := []byte(d)
	single := !strings.Contains(d, "/")
	for from := 0; ; {
		i := bytes.Index(line[from:], needle)
		if i < 0 {
			return false
		}
		i += from
		j := i + len(needle)
		if startBoundary(line, i) {
			if j < len(line) && line[j] == '/' {
				rest := line[j+1:]
				if len(rest) == 0 || bytes.HasPrefix(rest, []byte("**")) || (!pathChar(rest[0]) && rest[0] != '*') {
					return true
				}
			} else if !single && endBoundary(line, j) {
				return true
			}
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
