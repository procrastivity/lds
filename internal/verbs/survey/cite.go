package surveyverb

import (
	"bytes"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/procrastivity/lds/internal/markdown"
	"github.com/procrastivity/lds/internal/pathtext"
	checkverb "github.com/procrastivity/lds/internal/verbs/check"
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

var (
	inlineDestination = regexp.MustCompile(`\]\(([^)\n]*)\)`)
	definitionLine    = regexp.MustCompile(`(?m)^(\s{0,3}\[[^\]\n]+\]:\s*)(\S+)`)
)

// blankDestinations returns content with each link destination replaced
// by spaces. The offsets and the line numbers stay the same. The link
// resolver handles the destinations, so the path scan must not read them
// again: "./sub/n.md" in a link names a file below the page, not the root.
func blankDestinations(content []byte) []byte {
	out := bytes.Clone(content)
	blank := func(b []byte, from, to int) {
		for i := from; i < to; i++ {
			b[i] = ' '
		}
	}
	for _, m := range inlineDestination.FindAllSubmatchIndex(out, -1) {
		blank(out, m[2], m[3])
	}
	for _, m := range definitionLine.FindAllSubmatchIndex(out, -1) {
		blank(out, m[4], m[5])
	}
	return out
}

// pageCitations finds the files that the lds page c cites: by a path with
// a folder in it, and by a Markdown link. set holds the path needles for
// the folder of c, and targets holds the files that it can cite.
func pageCitations(c string, data []byte, set *needleSet, targets map[string]bool) map[string][]int {
	if bytes.IndexByte(data, 0) >= 0 {
		return nil
	}
	found := citations(blankDestinations(data), set, false)
	for _, l := range checkverb.PageLinks(c, markdown.Parse(string(data))) {
		if targets[l.Target] {
			if found == nil {
				found = map[string][]int{}
			}
			addLine(found, l.Target, l.Line)
		}
	}
	return found
}

// addLine records line for p once.
func addLine(m map[string][]int, p string, line int) {
	if !slices.Contains(m[p], line) {
		m[p] = append(m[p], line)
	}
}

// needleSet holds the needles for the citing files of one folder.
type needleSet struct {
	// byExt groups the file and base-name needles by the lowercase
	// extension of the text.
	byExt map[string][]needle
	// folders holds the folder needles.
	folders []needle
	// stems maps an upper-case stem to the one file that it can cite with
	// a hint. A test file does not use it.
	stems map[string]string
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
// "docs/". A folder that holds a tracked file that is not Markdown, at any
// depth (mixed), is not a docs folder, and no needle names it. The set
// also holds the citing file itself: the caller skips it.
func needlesFor(dir string, md, cite []string, bases map[string]string, mixed map[string]bool) *needleSet {
	set := &needleSet{byExt: map[string][]needle{}}
	folders, local := map[string][]string{}, map[string][]string{}
	for _, p := range md {
		ext := strings.ToLower(path.Ext(p))
		set.byExt[ext] = append(set.byExt[ext], needle{text: p, paths: []string{p}})
		if dir != "." && strings.HasPrefix(p, dir+"/") {
			set.byExt[ext] = append(set.byExt[ext], needle{text: p[len(dir)+1:], paths: []string{p}})
		}
	}
	for _, p := range cite {
		ext := strings.ToLower(path.Ext(p))
		if b, ok := bases[p]; ok {
			set.byExt[ext] = append(set.byExt[ext], needle{text: b, paths: []string{p}, base: true})
		}
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			if mixed[d] {
				continue
			}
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
	// A base name or a folder is a weak citation: it records the first
	// line only, and none when a full path already cites the file.
	add := func(p string, line int, weak bool) {
		if out == nil {
			out = map[string][]int{}
		}
		if weak && len(out[p]) > 0 {
			return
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
		strong, weak := candidates(line, set, inTest)
		for _, p := range strong {
			add(p, lineNo, false)
		}
		for _, p := range weak {
			add(p, lineNo, true)
		}
		lineNo++
		lineStart = i + 1
	}
	return out
}

// candidates returns the paths that line names by a full path or a
// path from the folder (strong), and by a base name or a folder (weak).
// The fast test is that the line holds a dot and an extension that one of
// the needles ends with. A test file has no weak citation.
func candidates(line []byte, set *needleSet, inTest bool) (strong, weak []string) {
	seenStrong, seenWeak := map[string]bool{}, map[string]bool{}
	addAll := func(ps []string, isWeak bool) {
		for _, p := range ps {
			switch {
			case isWeak && !seenWeak[p]:
				seenWeak[p] = true
				weak = append(weak, p)
			case !isWeak && !seenStrong[p]:
				seenStrong[p] = true
				strong = append(strong, p)
			}
		}
	}
	if !inTest && bytes.IndexByte(line, '/') >= 0 {
		for _, n := range set.folders {
			if namesFolder(line, n.text) {
				addAll(n.paths, true)
			}
		}
	}
	if !inTest && len(set.stems) > 0 {
		for _, p := range stemCitations(line, set.stems) {
			addAll([]string{p}, true)
		}
	}
	if bytes.IndexByte(line, '.') < 0 {
		return strong, weak
	}
	lower := bytes.ToLower(line)
	for ext, ns := range set.byExt {
		if !bytes.Contains(lower, []byte(ext)) {
			continue
		}
		for _, n := range ns {
			if n.base {
				if !inTest && namesBase(line, n.text) {
					addAll(n.paths, true)
				}
			} else if pathtext.Names(line, n.text) {
				addAll(n.paths, false)
			}
		}
	}
	return strong, weak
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
		before := i == 0 || (!pathtext.Alnum(line[i-1]) && line[i-1] != '_' && line[i-1] != '-' && line[i-1] != '.')
		if before && pathtext.EndBoundary(line, i+len(needle)) {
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
		if pathtext.StartBoundary(line, i) {
			if j < len(line) && line[j] == '/' {
				rest := line[j+1:]
				if len(rest) == 0 || bytes.HasPrefix(rest, []byte("**")) || (!pathtext.PathChar(rest[0]) && rest[0] != '*') {
					return true
				}
			} else if !single && pathtext.EndBoundary(line, j) {
				return true
			}
		}
		from = i + 1
	}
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

// citedBy formats the citations of one file as "path:line" text, sorted
// by path and then by line number. It returns the first limit entries and
// the number of the others.
func citedBy(by map[string][]int, limit int) (out []string, more int) {
	files := make([]string, 0, len(by))
	total := 0
	for file, lines := range by {
		files = append(files, file)
		total += len(lines)
	}
	slices.Sort(files)
	for _, file := range files {
		lines := slices.Clone(by[file])
		slices.Sort(lines)
		for _, l := range lines {
			if len(out) < limit {
				out = append(out, file+":"+strconv.Itoa(l))
			}
		}
	}
	return out, total - len(out)
}
