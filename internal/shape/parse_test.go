package shape

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/ldserr"
)

var (
	hexA = strings.Repeat("a", 64)
	hexB = strings.Repeat("b", 64)
)

const validManifest = `version: 1
sources:
  docs/brief.md: {sha256: "` + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" + `", lines: 520}
  docs/empty.md: {sha256: "` + "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" + `", lines: 0}
entries:
  - id: restart-lds
    from:
      - {file: docs/brief.md, lines: 12-48}
      - {file: docs/brief.md, lines: 50}
    to: engineering/decisions/0002-shape-route.md
    title: The shape route
    confidence: high
    reason: chooses between alternatives
  - id: "2024"
    from:
      - {file: docs/brief.md, lines: 60-60}
    to: engineering/specs/x.md
    confidence: low
    reason: a spec
excluded:
  - {file: docs/brief.md, lines: 400-430, reason: "plan steps, done"}
`

func TestParse_Valid(t *testing.T) {
	m, err := Parse("m.yaml", []byte(validManifest))
	if err != nil {
		t.Fatal(err)
	}
	want := &Manifest{
		Version: 1,
		Sources: map[string]Source{
			"docs/brief.md": {SHA256: hexA, Lines: 520, Line: 3},
			"docs/empty.md": {SHA256: hexB, Lines: 0, Line: 4},
		},
		Entries: []Entry{
			{
				ID: "restart-lds",
				From: []Span{
					{File: "docs/brief.md", Lines: Range{12, 48}, Line: 8},
					{File: "docs/brief.md", Lines: Range{50, 50}, Line: 9},
				},
				To:         "engineering/decisions/0002-shape-route.md",
				Title:      "The shape route",
				Confidence: ConfidenceHigh,
				Reason:     "chooses between alternatives",
				Line:       6,
			},
			{
				ID:         "2024",
				From:       []Span{{File: "docs/brief.md", Lines: Range{60, 60}, Line: 16}},
				To:         "engineering/specs/x.md",
				Confidence: ConfidenceLow,
				Reason:     "a spec",
				Line:       14,
			},
		},
		Excluded: []Exclusion{
			{File: "docs/brief.md", Lines: Range{400, 430}, Reason: "plan steps, done", Line: 21},
		},
	}
	if !reflect.DeepEqual(m, want) {
		t.Fatalf("Parse =\n%+v\nwant\n%+v", m, want)
	}
}

func TestParse_Minimal(t *testing.T) {
	for _, body := range []string{
		"version: 1\nsources: {}\n",
		"version: 1\nsources: {}\nentries: []\nexcluded: []\n",
	} {
		m, err := Parse("m.yaml", []byte(body))
		if err != nil {
			t.Fatalf("%q: %v", body, err)
		}
		if m.Version != 1 || len(m.Sources) != 0 || m.Entries != nil || m.Excluded != nil {
			t.Fatalf("%q: Parse = %+v", body, m)
		}
	}
}

// entryDoc is a manifest with one entry, whose fields are body (indented
// by four spaces in the file).
func entryDoc(body string) string {
	return "version: 1\nsources: {}\nentries:\n  - " + strings.ReplaceAll(strings.TrimSuffix(body, "\n"), "\n", "\n    ") + "\n"
}

const okEntry = `id: a
from:
  - {file: a.md, lines: 1-2}
to: b.md
confidence: high
reason: r
`

// withField returns okEntry with the line of key replaced by line, or
// dropped when line is "". For from, its list item goes too.
func withField(key, line string) string {
	var out []string
	for _, l := range strings.Split(strings.TrimSuffix(okEntry, "\n"), "\n") {
		switch {
		case strings.HasPrefix(l, key+":"):
			if line != "" {
				out = append(out, line)
			}
		case key == "from" && strings.HasPrefix(l, "  "):
		default:
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n") + "\n"
}

func excludedDoc(item string) string {
	return "version: 1\nsources: {}\nexcluded:\n  - " + item + "\n"
}

func sourcesDoc(item string) string {
	return "version: 1\nsources:\n  " + item + "\n"
}

func TestParse_Invalid(t *testing.T) {
	tests := []struct {
		name string
		body string
		// want is a part of the message, after "m.yaml:".
		want string
	}{
		// The file.
		{"empty", "", " the file is empty"},
		{"comment only", "# nothing\n", " the file is empty"},
		{"not YAML", "version: [1\n", "not valid YAML"},
		{"two documents", "version: 1\nsources: {}\n---\nversion: 1\n", "3: the file holds more than one YAML document"},
		{"top level a list", "- 1\n", "1: the top level must be a mapping"},
		{"unknown top key", "version: 1\nsources: {}\nextra: 1\n", "3: unknown key extra; known keys: version, sources, entries, excluded"},
		{"duplicate top key", "version: 1\nversion: 1\nsources: {}\n", "2: duplicate key version"},
		{"missing version", "sources: {}\n", "1: missing key version"},
		{"missing sources", "version: 1\n", "1: missing key sources"},
		{"version 2 without route", "version: 2\nsources: {}\n", "1: version 2 requires a route"},
		{"unknown version", "version: 3\nsources: {}\n", "1: version 3 is not supported"},
		{"version a string", "version: \"1\"\nsources: {}\n", "1: version must be a whole number"},

		// Sources.
		{"sources a list", "version: 1\nsources: []\n", "2: sources must be a mapping"},
		{"source path outside the root", sourcesDoc(`../a.md: {sha256: "` + hexA + `", lines: 1}`), "3: a source path \"../a.md\" must be a clean relative path"},
		{"source path under .lds", sourcesDoc(`.lds/a.md: {sha256: "` + hexA + `", lines: 1}`), "must not be inside .lds/"},
		{"source path not a string", sourcesDoc(`1: {sha256: "` + hexA + `", lines: 1}`), "3: a source path must be a string"},
		{"source listed twice", sourcesDoc(`a.md: {sha256: "` + hexA + `", lines: 1}` + "\n  " + `a.md: {sha256: "` + hexA + `", lines: 1}`), "4: source \"a.md\" is listed twice"},
		{"source a string", sourcesDoc(`a.md: x`), "3: sources[\"a.md\"] must be a mapping with sha256, lines"},
		{"source unknown key", sourcesDoc(`a.md: {sha256: "` + hexA + `", lines: 1, size: 2}`), "3: unknown key sources[\"a.md\"].size"},
		{"source missing sha256", sourcesDoc(`a.md: {lines: 1}`), "3: missing key sources[\"a.md\"].sha256"},
		{"source missing lines", sourcesDoc(`a.md: {sha256: "` + hexA + `"}`), "3: missing key sources[\"a.md\"].lines"},
		{"sha256 uppercase", sourcesDoc(`a.md: {sha256: "` + strings.ToUpper(hexA) + `", lines: 1}`), "sha256 must be 64 lowercase hex digits"},
		{"sha256 short", sourcesDoc(`a.md: {sha256: "abc", lines: 1}`), "sha256 must be 64 lowercase hex digits"},
		{"sha256 a list", sourcesDoc(`a.md: {sha256: [], lines: 1}`), "sha256 must be 64 lowercase hex digits"},
		{"lines negative", sourcesDoc(`a.md: {sha256: "` + hexA + `", lines: -1}`), "lines must not be less than 0"},
		{"lines a string", sourcesDoc(`a.md: {sha256: "` + hexA + `", lines: "3"}`), "lines must be a whole number"},
		{"lines a float", sourcesDoc(`a.md: {sha256: "` + hexA + `", lines: 1.5}`), "lines must be a whole number"},

		// Entries.
		{"entries a mapping", "version: 1\nsources: {}\nentries: {}\n", "3: entries must be a list"},
		{"entries null", "version: 1\nsources: {}\nentries:\n", "3: entries must be a list"},
		{"entry a string", "version: 1\nsources: {}\nentries:\n  - x\n", "4: entries[0] must be a mapping"},
		{"entry unknown key", entryDoc(okEntry + "status: ok\n"), "10: unknown key entries[0].status"},
		{"entry duplicate key", entryDoc(okEntry + "to: c.md\n"), "10: duplicate key entries[0].to"},
		{"entry missing id", entryDoc(withField("id", "")), "4: missing key entries[0].id"},
		{"entry missing from", entryDoc(withField("from", "")), "4: missing key entries[0].from"},
		{"entry missing to", entryDoc(withField("to", "")), "4: missing key entries[0].to"},
		{"entry missing confidence", entryDoc(withField("confidence", "")), "4: missing key entries[0].confidence"},
		{"entry missing reason", entryDoc(withField("reason", "")), "4: missing key entries[0].reason"},
		{"id uppercase", entryDoc(withField("id", "id: Abc")), "4: entries[0].id \"Abc\" must be lowercase"},
		{"id double hyphen", entryDoc(withField("id", "id: a--b")), "entries[0].id \"a--b\" must be lowercase"},
		{"id leading hyphen", entryDoc(withField("id", "id: -a")), "entries[0].id \"-a\" must be lowercase"},
		{"id trailing hyphen", entryDoc(withField("id", "id: a-")), "entries[0].id \"a-\" must be lowercase"},
		{"id underscore", entryDoc(withField("id", "id: a_b")), "entries[0].id \"a_b\" must be lowercase"},
		{"id empty", entryDoc(withField("id", `id: ""`)), "entries[0].id \"\" must be lowercase"},
		{"id a list", entryDoc(withField("id", "id: [a]")), "4: entries[0].id must be a string"},
		{"from a mapping", entryDoc(withField("from", "from: {file: a.md, lines: 1}")), "entries[0].from must be a list of at least one {file, lines}"},
		{"from empty", entryDoc(withField("from", "from: []")), "entries[0].from must be a list of at least one {file, lines}"},
		{"from item a string", entryDoc(withField("from", "from: [a.md]")), "entries[0].from[0] must be a mapping with file, lines"},
		{"from item unknown key", entryDoc(withField("from", "from: [{file: a.md, lines: 1, x: 1}]")), "unknown key entries[0].from[0].x"},
		{"from item missing file", entryDoc(withField("from", "from: [{lines: 1}]")), "missing key entries[0].from[0].file"},
		{"from item missing lines", entryDoc(withField("from", "from: [{file: a.md}]")), "missing key entries[0].from[0].lines"},
		{"from file outside the root", entryDoc(withField("from", "from: [{file: /a.md, lines: 1}]")), "entries[0].from[0].file \"/a.md\" must be a clean relative path"},
		{"from file not clean", entryDoc(withField("from", "from: [{file: a/./b.md, lines: 1}]")), "must be a clean relative path"},
		{"to empty", entryDoc(withField("to", `to: ""`)), "entries[0].to must not be empty"},
		{"to a list", entryDoc(withField("to", "to: [b.md]")), "entries[0].to must be a string"},
		{"title empty", entryDoc(okEntry + "title: \"\"\n"), "entries[0].title must not be empty"},
		{"title blank", entryDoc(okEntry + "title: \"  \"\n"), "entries[0].title must not be blank"},
		{"title two lines", entryDoc(okEntry + "title: \"a\\nb\"\n"), "entries[0].title must be one line with no control characters"},
		{"title block scalar", entryDoc(okEntry + "title: |\n  a\n"), "entries[0].title must be one line"},
		{"title a tab", entryDoc(okEntry + "title: \"a\\tb\"\n"), "entries[0].title must be one line"},
		{"title a DEL", entryDoc(okEntry + "title: \"a\\x7fb\"\n"), "entries[0].title must be one line"},
		{"title a number", entryDoc(okEntry + "title: 7\n"), "entries[0].title must be a string"},
		{"confidence unknown", entryDoc(withField("confidence", "confidence: certain")), "entries[0].confidence \"certain\" is not one of high, medium, low"},
		{"confidence uppercase", entryDoc(withField("confidence", "confidence: High")), "is not one of high, medium, low"},
		{"reason empty", entryDoc(withField("reason", `reason: ""`)), "entries[0].reason must not be empty"},
		{"reason blank", entryDoc(withField("reason", `reason: " "`)), "entries[0].reason must not be blank"},
		{"reason null", entryDoc(withField("reason", "reason:")), "entries[0].reason must be a string"},

		// Ranges.
		{"range zero", entryDoc(withField("from", "from: [{file: a.md, lines: 0}]")), "lines \"0\" is not A-B or A"},
		{"range starts at zero", entryDoc(withField("from", "from: [{file: a.md, lines: 0-3}]")), "lines \"0-3\" is not A-B or A"},
		{"range backwards", entryDoc(withField("from", "from: [{file: a.md, lines: 5-3}]")), "lines \"5-3\" ends before it starts"},
		{"range open end", entryDoc(withField("from", "from: [{file: a.md, lines: 5-}]")), "lines \"5-\" is not A-B or A"},
		{"range words", entryDoc(withField("from", "from: [{file: a.md, lines: a-b}]")), "lines \"a-b\" is not A-B or A"},
		{"range spaces", entryDoc(withField("from", `from: [{file: a.md, lines: "1 - 2"}]`)), "is not A-B or A"},
		{"range leading zero", entryDoc(withField("from", `from: [{file: a.md, lines: "01"}]`)), "lines \"01\" is not A-B or A"},
		{"range negative", entryDoc(withField("from", "from: [{file: a.md, lines: -3}]")), "lines \"-3\" is not A-B or A"},
		{"range too large", entryDoc(withField("from", "from: [{file: a.md, lines: 1-99999999999999999999}]")), "is too large"},
		{"range a list", entryDoc(withField("from", "from: [{file: a.md, lines: [1, 2]}]")), "entries[0].from[0].lines must be A-B or A"},

		// Exclusions.
		{"excluded a mapping", "version: 1\nsources: {}\nexcluded: {}\n", "3: excluded must be a list"},
		{"exclusion a string", excludedDoc("x"), "4: excluded[0] must be a mapping with file, lines, reason"},
		{"exclusion unknown key", excludedDoc("{file: a.md, lines: 1, reason: r, id: x}"), "unknown key excluded[0].id"},
		{"exclusion missing file", excludedDoc("{lines: 1, reason: r}"), "missing key excluded[0].file"},
		{"exclusion missing lines", excludedDoc("{file: a.md, reason: r}"), "missing key excluded[0].lines"},
		{"exclusion missing reason", excludedDoc("{file: a.md, lines: 1}"), "missing key excluded[0].reason"},
		// An unquoted comma in a flow mapping starts a new key.
		{"exclusion reason with a bare comma", excludedDoc("{file: a.md, lines: 1, reason: plan steps, done}"), "4: unknown key excluded[0].done"},
		{"exclusion reason blank", excludedDoc(`{file: a.md, lines: 1, reason: "  "}`), "excluded[0].reason must not be blank"},
		{"exclusion bad range", excludedDoc("{file: a.md, lines: 3-2, reason: r}"), "excluded[0].lines \"3-2\" ends before it starts"},
		{"exclusion bad file", excludedDoc("{file: ../a.md, lines: 1, reason: r}"), "excluded[0].file \"../a.md\" must be a clean relative path"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse("m.yaml", []byte(tt.body))
			var le *ldserr.Error
			if !errors.As(err, &le) || le.Code != CodeManifestInvalid {
				t.Fatalf("err = %v, want a %s error\nbody:\n%s", err, CodeManifestInvalid, tt.body)
			}
			if !strings.HasPrefix(le.Message, "m.yaml:") || !strings.Contains(le.Message, tt.want) {
				t.Fatalf("message = %q, want it to hold %q\nbody:\n%s", le.Message, tt.want, tt.body)
			}
		})
	}
}

func TestParseRange(t *testing.T) {
	tests := []struct {
		in      string
		want    Range
		wantErr bool
	}{
		{in: "1", want: Range{1, 1}},
		{in: "12-48", want: Range{12, 48}},
		{in: "7-7", want: Range{7, 7}},
		{in: "0", wantErr: true},
		{in: "", wantErr: true},
		{in: "3-2", wantErr: true},
		{in: "1-0", wantErr: true},
		{in: "-1", wantErr: true},
		{in: "1-2-3", wantErr: true},
		{in: "1,2", wantErr: true},
		{in: " 1", wantErr: true},
	}
	for _, tt := range tests {
		got, err := ParseRange(tt.in)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("ParseRange(%q) = %v, %v; want %v, error %v", tt.in, got, err, tt.want, tt.wantErr)
		}
	}
}

func TestRange_StringLen(t *testing.T) {
	for _, tt := range []struct {
		r    Range
		s    string
		n    int
		back Range
	}{
		{Range{3, 3}, "3", 1, Range{3, 3}},
		{Range{12, 48}, "12-48", 37, Range{12, 48}},
	} {
		if tt.r.String() != tt.s || tt.r.Len() != tt.n {
			t.Errorf("%#v: String = %q, Len = %d; want %q, %d", tt.r, tt.r.String(), tt.r.Len(), tt.s, tt.n)
		}
		if back, err := ParseRange(tt.r.String()); err != nil || back != tt.back {
			t.Errorf("%#v: ParseRange(String) = %v, %v", tt.r, back, err)
		}
	}
}
