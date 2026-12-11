package validate

import (
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/shape"
)

func manifestOf(sources []string, entries ...shape.Entry) *shape.Manifest {
	m := &shape.Manifest{Sources: map[string]shape.Source{}, Entries: entries}
	for _, s := range sources {
		m.Sources[s] = shape.Source{}
	}
	return m
}

func TestComposeFormerIDs_LinkAndCodeSpans(t *testing.T) {
	m := manifestOf([]string{"a b.md"}, shape.Entry{
		ID:      "x",
		From:    []shape.Span{{File: "a b.md"}},
		To:      "engineering/specs/my page (v2).md",
		Aliases: []string{"[x](nowhere.md)", "*D2*"},
	})
	f := ComposeFormerIDs(testConfig(), m, nil, false)
	if f == nil || f.State != FormerIDsMissing || f.Rows != 2 {
		t.Fatalf("former IDs = %+v", f)
	}
	text := string(f.Data)
	for _, want := range []string{
		"| `[x](nowhere.md)` | `a b.md` | [engineering/specs/my page (v2).md](../specs/my%20page%20%28v2%29.md) |\n",
		"| `*D2*` | `a b.md` |",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
}

func TestComposeFormerIDs_Merge(t *testing.T) {
	cfg := testConfig()
	m := manifestOf([]string{"a.md"}, shape.Entry{ID: "x", From: []shape.Span{{File: "a.md"}}, To: "engineering/specs/x.md", Aliases: []string{"D1"}})
	first := ComposeFormerIDs(cfg, m, nil, false)
	// A row of another route goes first, and stays.
	other := "| `Z9` | `other.md` | [z](../specs/z.md) |"
	page := strings.Replace(string(first.Data), "| --- | --- | --- |\n", "| --- | --- | --- |\n"+other+"\n", 1)
	got := ComposeFormerIDs(cfg, m, []byte(page), true)
	if got.State != FormerIDsCurrent || !strings.Contains(string(got.Data), other) {
		t.Fatalf("got %+v\n%s", got, got.Data)
	}
	// No alias: the rows of this route go.
	m.Entries[0].Aliases = nil
	got = ComposeFormerIDs(cfg, m, []byte(page), true)
	if got == nil || got.State != FormerIDsStale || got.Rows != 1 || strings.Contains(string(got.Data), "D1") {
		t.Fatalf("got %+v", got)
	}
	// No alias and no row of this route: nothing to write.
	if got = ComposeFormerIDs(cfg, m, got.Data, true); got != nil {
		t.Fatalf("got %+v", got)
	}
	// A foreign page is never merged.
	m.Entries[0].Aliases = []string{"D1"}
	if got = ComposeFormerIDs(cfg, m, []byte("# Mine\n"), true); got.State != FormerIDsForeign || got.Data != nil {
		t.Fatalf("got %+v", got)
	}
}
