package markdown

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestSlug(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Some Header", "some-header"},
		{"API `read_file`!", "api-read_file"},
		{"A  B", "a--b"},
		{"Hello, World!", "hello-world"},
		{"Diátaxis", "diátaxis"},
		{"Step 2b: Reconcile with contract v1.7", "step-2b-reconcile-with-contract-v17"},
		{"*Run*", "run"},
		{"**Bold** and _emph_", "bold-and-emph"},
		{"snake_case_name", "snake_case_name"},
		{"__init__ method", "init-method"},
		{`\_literal\_`, "_literal_"},
		{"[Link text](x.md) here", "link-text-here"},
		{"![logo](logo.png) Title", "-title"},
		{"Tom &amp; Jerry", "tom--jerry"},
		{"caf&eacute;", "café"},
		{"A<br>B", "ab"},
		{"``Run``", "run"},
		{"`` `tick` ``", "tick"},
		{"A\tB", "ab"},
		{"Ελληνικά Τίτλος", "ελληνικά-τίτλος"},
		{"日本語", "日本語"},
		{"x² ½", "x-"},
		{"C#", "c"},
		{"", ""},
	} {
		if got := Slug(tc.in); got != tc.want {
			t.Errorf("Slug(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHeadings_Anchors(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		want          []string
	}{
		{"duplicates", "# Run\n## Run-1\n### Run\n# Run\n", []string{"run", "run-1", "run-2", "run-3"}},
		{"numbered collision", "# Run\n## Run\n# Run-1\n", []string{"run", "run-1", "run-1-1"}},
		{"closing hashes and code", "# API `read_file`!\r\n  ## A  B ###\n### Hello, World!\n~~~sh\n# Hidden\n~~~\n", []string{"api-read_file", "a--b", "hello-world"}},
		{"invalid fence is prose", "```not`a`fence\n# Visible\n", []string{"visible"}},
		{"unicode", "# Café\n", []string{"café"}},
		{"blockquote heading", "# Run\n> ## Quoted\n", []string{"run", "quoted"}},
		{"html comment is fine", "# Run\n<!-- lds: guidance -->\n<br>\n", []string{"run"}},
		{"thematic break after blank", "# Run\n\n---\n", []string{"run"}},
		{"front matter", "---\ntitle: x\n---\n# Run\n", []string{"run"}},
		{"empty heading", "#\n# Run\n", []string{"", "run"}},
		{"indented code is not a heading", "Para\n\n    # Code\n", []string{}},
		{"table separator", "| a |\n| --- |\n# Run\n", []string{"run"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hs, reason := Parse(tc.content).Headings()
			if reason != "" {
				t.Fatalf("give-up %q", reason)
			}
			got := []string{}
			for _, h := range hs {
				got = append(got, h.Anchor)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("anchors = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHeadings_GiveUp(t *testing.T) {
	for name, content := range map[string]string{
		"setext":              "Run\n===\n",
		"setext dash":         "# A\nRun\n---\n",
		"html id":             "# Run\n<a id=\"custom\"></a>\n",
		"html name":           "<a name=\"x\"></a>\n",
		"html heading":        "<h2>Title</h2>\n",
		"list item heading":   "- # Item\n",
		"indented in a list":  "- item\n\n    # Ambiguous\n",
		"nested setext quote": "# Run\n> Quoted\n> ===\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, reason := Parse(content).Anchors(); reason == "" {
				t.Fatalf("want a give-up reason for %q", content)
			}
		})
	}
	// HTML inside a code span does not give up.
	if _, reason := Parse("# Run\n`<a id=\"x\">`\n").Anchors(); reason != "" {
		t.Fatalf("code span HTML gave up: %s", reason)
	}
}

func TestParse_MasksCode(t *testing.T) {
	data, err := os.ReadFile("testdata/page.md")
	if err != nil {
		t.Fatal(err)
	}
	p := Parse(string(data))
	if len(p.Lines) != 26 {
		t.Fatalf("lines = %d, want 26", len(p.Lines))
	}
	if want := []Block{{Start: 5, End: 8, Closed: true}}; !reflect.DeepEqual(p.Fences, want) {
		t.Fatalf("fences = %+v, want %+v", p.Fences, want)
	}
	for _, line := range []int{5, 6, 7, 8, 13} {
		if !p.Code[line-1] || p.Prose[line-1] != "" {
			t.Errorf("line %d: code=%v prose=%q, want masked", line, p.Code[line-1], p.Prose[line-1])
		}
	}
	if p.Code[16] {
		t.Errorf("line 17 (list continuation) masked as code")
	}
	if strings.Contains(p.Prose[2], "code.md") {
		t.Errorf("code span not masked: %q", p.Prose[2])
	}
	hs, reason := p.Headings()
	if reason != "" {
		t.Fatal(reason)
	}
	var got []string
	for _, h := range hs {
		got = append(got, h.Anchor)
	}
	if want := []string{"diátaxis-and-the-tracks", "run", "run-1", "quoted-heading"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("anchors = %q, want %q", got, want)
	}
}

func TestLinks_Page(t *testing.T) {
	data, err := os.ReadFile("testdata/page.md")
	if err != nil {
		t.Fatal(err)
	}
	links, skips := Parse(string(data)).Links()
	want := []Link{
		{Line: 3, Kind: Inline, Target: "other.md#section"},
		{Line: 15, Kind: Inline, Target: "list.md"},
		{Line: 17, Kind: Inline, Target: "deep.md"},
		{Line: 20, Kind: Inline, Target: "quoted.md"},
		{Line: 22, Kind: Reference, Label: "Some  Label", Target: "ref.md#run-1"},
		{Line: 22, Kind: Reference, Label: "Collapsed", Target: "coll.md"},
	}
	if !reflect.DeepEqual(links, want) {
		t.Fatalf("links =\n%+v\nwant\n%+v", links, want)
	}
	if len(skips) != 0 {
		t.Fatalf("skips = %+v, want none", skips)
	}
}

func TestLinks_Cases(t *testing.T) {
	for _, tc := range []struct {
		name      string
		content   string
		targets   []string
		skipCodes []string
	}{
		{"code spans and fences", "`[not](a.md)` [real](present.md)\n`` ` [not](b.md) ``\n~~~sh\n[not](c.md)\n[code-ref]: d.md\n~~~\n", []string{"present.md"}, nil},
		{"title and escape", "[titled](present.md \"User guide\") \\[literal](c.md)\n", []string{"present.md"}, nil},
		{"nested parens", "[x](nested(path).md)\n", nil, []string{SkipUnsupported}},
		{"empty target", "[x]()\n", nil, []string{SkipUnsupported}},
		{"angle", "[a](<present.md>) [r][a]\n[a]: <present.md>\n[b](<broken.md)\n", []string{"present.md", "present.md"}, []string{SkipUnsupported}},
		{"angle with space", "[a](<my file.md>)\n", []string{"my file.md"}, nil},
		{"image", "![alt](img.png) ![ref][a]\n[a]: img.png\n", nil, []string{SkipImage, SkipImage}},
		{"shortcut", "see [a] here\n[a]: x.md\n", nil, []string{SkipShortcut}},
		{"bracket text is not a shortcut", "see [not defined] here\n", nil, nil},
		{"autolink", "<https://example.com> and <me@example.com> and <root>\n", nil, []string{SkipAutolink, SkipAutolink}},
		{"html link", "<a href=\"x.md\">x</a>\n", nil, []string{SkipHTML}},
		{"external stays a link", "[e](https://example.com)\n", []string{"https://example.com"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			links, skips := Parse(tc.content).Links()
			var targets, codes []string
			for _, l := range links {
				targets = append(targets, l.Target)
			}
			for _, s := range skips {
				codes = append(codes, s.Code)
			}
			if !reflect.DeepEqual(targets, tc.targets) || !reflect.DeepEqual(codes, tc.skipCodes) {
				t.Fatalf("targets = %q (want %q), skips = %q (want %q)", targets, tc.targets, codes, tc.skipCodes)
			}
		})
	}
}

func TestLinks_Undefined(t *testing.T) {
	links, _ := Parse("[x][missing] and [y][]\n").Links()
	if len(links) != 2 || links[0].Kind != Undefined || links[0].Label != "missing" || links[1].Label != "y" {
		t.Fatalf("links = %+v, want two undefined references", links)
	}
}

func TestFirstH1(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"# Title\n", "Title", true},
		{"   # Indented three ##\n", "Indented three", true},
		{"## Two\n# One\n# Again\n", "One", true},
		{"---\ntitle: x\n---\n# After front matter\n", "After front matter", true},
		{"```\n# code\n```\n", "", false},
		{"    # indented code\n", "", false},
		{"> # quoted\n", "", false},
		{"Setext\n===\n", "", false},
		{"#\n", "", true},
		{"#hashtag\n", "", false},
	}
	for _, tt := range tests {
		got, ok := Parse(tt.in).FirstH1()
		if got != tt.want || ok != tt.ok {
			t.Errorf("FirstH1(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestATXHeading(t *testing.T) {
	tests := []struct {
		in    string
		n     int
		level int
		text  string
		ok    bool
	}{
		{"## Appendices\n", 1, 2, "Appendices", true},
		{"   ## Closed ##  \n", 1, 2, "Closed", true},
		{"# A\n\n### C\n", 3, 3, "C", true},
		{"Text\n", 1, 0, "", false},
		{"```\n## code\n```\n", 2, 0, "", false},
		{"    ## indented code\n", 1, 0, "", false},
		{"> ## quoted\n", 1, 0, "", false},
		{"##nospace\n", 1, 0, "", false},
		{"## A\n", 0, 0, "", false},
		{"## A\n", 2, 0, "", false},
	}
	for _, tt := range tests {
		level, text, ok := Parse(tt.in).ATXHeading(tt.n)
		if level != tt.level || text != tt.text || ok != tt.ok {
			t.Errorf("ATXHeading(%q, %d) = %d, %q, %v; want %d, %q, %v", tt.in, tt.n, level, text, ok, tt.level, tt.text, tt.ok)
		}
	}
}

func TestSetextUnderlines(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want []int
	}{
		{"none", "# A\n\ntext\n", nil},
		{"equals and dashes", "Title\n=====\n\nSub\n---\n", []int{2, 5}},
		{"in a quote", "> Title\n> ===\n", []int{2}},
		{"thematic break after a blank line", "text\n\n---\n", nil},
		{"after an ATX heading", "# A\n---\n", nil},
		{"after a list item", "- item\n---\n", nil},
		{"in a fence", "```\nTitle\n===\n```\n", nil},
		{"many", "a\n=\nb\n-\n", []int{2, 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Parse(tc.in).SetextUnderlines(); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("SetextUnderlines = %v, want %v", got, tc.want)
			}
		})
	}
}
