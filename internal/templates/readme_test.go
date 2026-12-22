package templates

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"testing"

	rootassets "github.com/procrastivity/lds/assets"
)

func TestReadmes_Names(t *testing.T) {
	var got []string
	for _, r := range Readmes() {
		got = append(got, r.Asset)
	}
	want := []string{
		"templates/readme-engineering.md",
		"templates/readme-decisions.md",
		"templates/readme-product.md",
		"templates/readme-architecture.md",
		"templates/readme-specs.md",
		"templates/readme-reference.md",
		"templates/readme-behaviors.md",
		"templates/readme-implementation.md",
		"templates/readme-user.md",
		"templates/readme-user-type.md",
		"templates/readme-other.md",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Readmes() = %v, want %v", got, want)
	}
	if _, ok := LayerReadme("features"); ok {
		t.Fatal("LayerReadme accepts an unknown layer")
	}
	if got := UserReadme().Vars; !slices.Equal(got, []string{"engineering", "explanation", "getting_started", "guides", "other", "reference", "stay"}) {
		t.Fatalf("UserReadme().Vars = %v", got)
	}
}

var (
	guidance = regexp.MustCompile(`<!--\s*lds:`)
	todo     = regexp.MustCompile(`\bTODO:`)
)

// TestReadmes_Templates checks each README template's shape: its
// placeholders are exactly its Vars, it starts with an H1, it ends with
// one newline, and it has no guidance comment or TODO: stub, which check
// reports (init plan item I).
func TestReadmes_Templates(t *testing.T) {
	for _, r := range Readmes() {
		t.Run(r.Asset, func(t *testing.T) {
			data, err := rootassets.FS.ReadFile(r.Asset)
			if err != nil {
				t.Fatal(err)
			}
			used, err := Placeholders(data)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(used, r.Vars) {
				t.Fatalf("placeholders %v, Vars %v", used, r.Vars)
			}
			if !bytes.HasPrefix(data, []byte("# ")) {
				t.Fatal("the template does not start with an H1")
			}
			if !bytes.HasSuffix(data, []byte("\n")) || bytes.HasSuffix(data, []byte("\n\n")) {
				t.Fatal("the template must end with exactly one newline")
			}
			if guidance.Match(data) || todo.Match(data) {
				t.Fatal("the template has a <!-- lds: --> comment or a TODO: stub")
			}
			if bytes.Contains(data, []byte("\r")) || bytes.Contains(data, []byte(" \n")) {
				t.Fatal("the template has a carriage return or trailing spaces")
			}
			// Each index variable stands on a line of its own, so a
			// multi-line value renders as whole lines. VarEngineering is a
			// link destination inside a line.
			for _, v := range r.Vars {
				if v == VarTitle {
					continue // the type title is in the H1
				}
				if v == VarEngineering {
					if !bytes.Contains(data, []byte("]({{"+v+"}})")) {
						t.Fatalf("{{%s}} is not a link destination", v)
					}
					continue
				}
				if v == VarOther {
					if !bytes.Contains(data, []byte(").{{"+v+"}}\n")) {
						t.Fatalf("{{%s}} is not at the end of a line of prose", v)
					}
					continue
				}
				if !bytes.Contains(data, []byte("\n\n{{"+v+"}}\n")) {
					t.Fatalf("{{%s}} is not on a line of its own after a blank line", v)
				}
			}
		})
	}
}

func TestOtherSentence(t *testing.T) {
	if got := OtherSentence(false); got != "" {
		t.Fatalf("no pages: %q, want empty", got)
	}
	got := OtherSentence(true)
	want := " Files that fit no user type are in the [other files](other/). They are history, not documentation."
	if got != want {
		t.Fatalf("sentence = %q, want %q", got, want)
	}
}

func TestIndex(t *testing.T) {
	tests := []struct {
		name    string
		entries []Entry
		want    string
	}{
		{"empty", nil, "No pages yet."},
		{"one", []Entry{{"vision.md", "Vision"}}, "- [Vision](vision.md)"},
		{"sorted by file", []Entry{
			{"b.md", "A title"},
			{"a.md", "Z title"},
			{"0001-x.md", "X"},
		}, "- [X](0001-x.md)\n- [Z title](a.md)\n- [A title](b.md)"},
		{"title as is, file as a destination", []Entry{{"getting-started/a b.md", "x & *y*"}}, "- [x & *y*](<getting-started/a b.md>)"},
		{"sorted by file, not by destination", []Entry{{"b.md", "B"}, {"a b.md", "A"}}, "- [A](<a b.md>)\n- [B](b.md)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Index(tt.entries); got != tt.want {
				t.Fatalf("Index = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestIndex_DoesNotChangeInput(t *testing.T) {
	in := []Entry{{"b.md", "B"}, {"a.md", "A"}}
	Index(in)
	if in[0].File != "b.md" {
		t.Fatal("Index sorted the caller's slice")
	}
}

func TestLayerList(t *testing.T) {
	if got := LayerList(nil); got != "No layers in use." {
		t.Fatalf("LayerList(nil) = %q", got)
	}
	got := LayerList([]Entry{{"specs/", "Specs"}, {"decisions/", "Decisions"}})
	if want := "- [Specs](specs/)\n- [Decisions](decisions/)"; got != want {
		t.Fatalf("LayerList = %q, want %q (the given order)", got, want)
	}
}

// TestReadmes_RenderEndsWithOneNewline renders each README with an empty
// and a full index: the file ends with exactly one newline either way.
func TestReadmes_RenderEndsWithOneNewline(t *testing.T) {
	for _, r := range Readmes() {
		data, err := rootassets.FS.ReadFile(r.Asset)
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range []string{Index(nil), Index([]Entry{{"a.md", "A"}, {"b.md", "B"}})} {
			vars := map[string]string{}
			for _, v := range r.Vars {
				vars[v] = value
				if v == VarEngineering {
					vars[v] = "../engineering/"
				}
			}
			out, err := Render(data, vars)
			if err != nil {
				t.Fatalf("%s: %v", r.Asset, err)
			}
			if !strings.HasSuffix(string(out), "\n") || strings.HasSuffix(string(out), "\n\n") {
				t.Fatalf("%s: rendered file does not end with exactly one newline", r.Asset)
			}
		}
	}
}

func TestDest(t *testing.T) {
	tests := []struct{ in, want string }{
		{"vision.md", "vision.md"},
		{"../engineering/", "../engineering/"},
		{"Diátaxis.md", "Diátaxis.md"},
		{"[draft].md", "[draft].md"},
		{"a b.md", "<a b.md>"},
		{"my docs/a b.md", "<my docs/a b.md>"},
		{"a(1).md", "a%281%29.md"},
		{"a (1).md", "a%20%281%29.md"},
		{"<x>.md", "%3Cx%3E.md"},
		{"100%.md", "100%25.md"},
		{"c#.md", "c%23.md"},
		{"why?.md", "why%3F.md"},
		{"a:b.md", "a%3Ab.md"},
		{`a\b.md`, "a%5Cb.md"},
		{"{{x}}.md", "%7B%7Bx%7D%7D.md"},
		{"tab\there.md", "tab%09here.md"},
	}
	for _, tt := range tests {
		if got := Dest(tt.in); got != tt.want {
			t.Errorf("Dest(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// TestShippedAuthorityOrders pins the retired text: a README that v0.0.7
// rendered holds these bytes, so it must not change.
func TestShippedAuthorityOrders(t *testing.T) {
	const retired = "1. Decisions: the accepted ADRs. To change one, write a new ADR that\n   supersedes it.\n2. Product\n"
	got := ShippedAuthorityOrders("decisions/README.md", false)
	if len(got) != 3 || !strings.HasPrefix(got[0], retired) || got[2] != AuthorityOrder("decisions/README.md", false) {
		t.Fatalf("shipped values: %q", got)
	}
}
