// Package survey holds the survey state, .lds/survey/manifest.yaml: the
// Markdown files of a project, the kind that lds suggests for each, and
// the disposition that the skill and the user give it (survey spec). It
// parses, validates and encodes the state, and sorts a path into a kind.
package survey

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
)

// Dir is the survey workspace below the project root.
const Dir = project.MarkerDir + "/survey"

// File is the survey state's path below the project root.
const File = Dir + "/manifest.yaml"

// Version is the only state version this build reads and writes.
const Version = 1

// CodeInvalid is the refusal for a state that does not parse or breaks a
// validation rule.
const CodeInvalid = "refusal.survey-invalid"

// The kinds that lds suggests, in the order that the spec ranks them.
const (
	KindLDSPage     = "lds-page"
	KindToolState   = "tool-state"
	KindVendored    = "vendored"
	KindFixture     = "fixture"
	KindLegal       = "legal"
	KindCited       = "cited"
	KindRootReadme  = "root-readme"
	KindLocalReadme = "local-readme"
	KindDoc         = "doc"
)

// Kinds lists the kinds in rank order.
var Kinds = []string{
	KindLDSPage, KindToolState, KindVendored, KindFixture, KindLegal,
	KindCited, KindRootReadme, KindLocalReadme, KindDoc,
}

// The dispositions.
const (
	DispShape     = "shape"
	DispMoveOther = "move-other"
	DispStay      = "stay"
	DispIgnore    = "ignore"
)

// Dispositions lists the four dispositions.
var Dispositions = []string{DispShape, DispMoveOther, DispStay, DispIgnore}

// The tracks that a move-other file can name.
const (
	TrackEngineering = "engineering"
	TrackUser        = "user"
)

// State is a parsed survey state.
type State struct {
	Version int             `yaml:"version"`
	Head    string          `yaml:"head"`
	Dirty   bool            `yaml:"dirty"`
	Files   map[string]Item `yaml:"files"`

	// lines holds the line of each file entry, for messages.
	lines map[string]int
}

// Item is the record of one Markdown file. The CLI writes every field
// except Disposition, Track and Note.
type Item struct {
	SHA256      string   `yaml:"sha256"`
	Lines       int      `yaml:"lines"`
	Kind        string   `yaml:"kind"`
	CitedBy     []string `yaml:"cited_by,omitempty,flow"`
	CitedMore   int      `yaml:"cited_more,omitempty"`
	Changed     bool     `yaml:"changed,omitempty"`
	Disposition string   `yaml:"disposition,omitempty"`
	Track       string   `yaml:"track,omitempty"`
	Note        string   `yaml:"note,omitempty"`
}

var sha256Text = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Parse reads data as a survey state. file names the state in messages.
// It checks the form: the keys, the types, and the values. Validate
// checks the rules that need the project.
func Parse(file string, data []byte) (*State, error) {
	var node yaml.Node
	if err := yaml.Unmarshal(data, &node); err != nil {
		return nil, invalid(file, 0, err.Error()+yamlHint)
	}
	if node.Kind != yaml.DocumentNode || len(node.Content) != 1 || node.Content[0].Kind != yaml.MappingNode {
		return nil, invalid(file, 1, "the state must be a mapping with version, head, dirty and files")
	}
	top := node.Content[0]
	keys := map[string]*yaml.Node{}
	for i := 0; i+1 < len(top.Content); i += 2 {
		keys[top.Content[i].Value] = top.Content[i+1]
	}
	for _, k := range []string{"version", "head", "dirty", "files"} {
		if keys[k] == nil {
			return nil, invalid(file, top.Line, "the key "+k+" is required")
		}
	}

	var st State
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&st); err != nil && !errors.Is(err, io.EOF) {
		return nil, invalid(file, 0, err.Error())
	}
	if st.Files == nil {
		st.Files = map[string]Item{}
	}
	st.lines = map[string]int{}
	files := keys["files"]
	for i := 0; i+1 < len(files.Content); i += 2 {
		st.lines[files.Content[i].Value] = files.Content[i].Line
	}
	if st.Version != Version {
		return nil, invalid(file, keys["version"].Line, fmt.Sprintf("version must be %d", Version))
	}
	for _, p := range sortedPaths(st.Files) {
		it, line := st.Files[p], st.lines[p]
		switch {
		case !validPath(p):
			return nil, invalid(file, line, fmt.Sprintf("%s must be a relative path inside the root, with no ..", p))
		case !sha256Text.MatchString(it.SHA256):
			return nil, invalid(file, line, p+": sha256 must be 64 lowercase hex digits")
		case it.Lines < 0:
			return nil, invalid(file, line, p+": lines must not be negative")
		case !slices.Contains(Kinds, it.Kind):
			return nil, invalid(file, line, fmt.Sprintf("%s: kind must be one of %s", p, strings.Join(Kinds, ", ")))
		}
	}
	return &st, nil
}

// Validate checks the rules of the disposition fields. userTrackOK tells
// whether track: user is allowed: .lds/config.yaml names a user track, or
// does not exist yet. file names the state in messages.
func (s *State) Validate(file string, userTrackOK bool) error {
	for _, p := range sortedPaths(s.Files) {
		it, line := s.Files[p], s.lines[p]
		switch {
		case it.Disposition != "" && !slices.Contains(Dispositions, it.Disposition):
			return invalid(file, line, fmt.Sprintf("%s: disposition must be one of %s", p, strings.Join(Dispositions, ", ")))
		case it.Disposition == DispMoveOther && it.Track == "":
			return invalid(file, line, p+": track is required with move-other")
		case it.Disposition != DispMoveOther && it.Track != "":
			return invalid(file, line, p+": track is only for move-other")
		case it.Track != "" && it.Track != TrackEngineering && it.Track != TrackUser:
			return invalid(file, line, p+": track must be engineering or user")
		case it.Track == TrackUser && !userTrackOK:
			return invalid(file, line, p+": track user needs a user track in .lds/config.yaml")
		}
	}
	return nil
}

// Encode returns the state as YAML.
func (s *State) Encode() ([]byte, error) {
	out := *s
	if out.Files == nil {
		out.Files = map[string]Item{}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&out); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Paths returns the file paths, sorted.
func (s *State) Paths() []string { return sortedPaths(s.Files) }

// Decisions returns the entries of a valid survey state for optional
// consumers such as init and check. Missing, unreadable or invalid state
// gives no decisions, so it cannot hide findings or generate stay links.
// The survey verb itself reports state errors.
func Decisions(root *safefs.Root, userTrackOK bool) map[string]Item {
	data, err := root.ReadFile(File, 4<<20)
	if err != nil {
		return nil
	}
	st, err := Parse(File, data)
	if err != nil || st.Validate(File, userTrackOK) != nil {
		return nil
	}
	return st.Files
}

func sortedPaths(m map[string]Item) []string {
	out := make([]string, 0, len(m))
	for p := range m {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

func validPath(p string) bool {
	return p != "" && p != "." && !path.IsAbs(p) && path.Clean(p) == p &&
		p != ".." && !strings.HasPrefix(p, "../") && !strings.Contains(p, "\\")
}

// yamlHint tells how to repair a state that does not parse as YAML. It
// does not offer --fresh, because that drops every disposition.
const yamlHint = ". Quote a note that holds a colon followed by a space, or a #, with double quotes. Do not run lds survey --fresh: it drops every disposition"

func invalid(file string, line int, rule string) error {
	where := file
	if line > 0 {
		where = fmt.Sprintf("%s:%d", file, line)
	}
	fix := "fix the file"
	if line > 0 {
		fix = "fix that line of the file"
	}
	return ldserr.New(CodeInvalid, fmt.Sprintf("%s: %s; %s", where, rule, fix))
}
