package validate

import (
	"strconv"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/shape"
)

func TestComposeHealed(t *testing.T) {
	src := strings.Join([]string{
		"# Handoff",
		"",
		"[guide](../guides/x.md) and [root](../../README.md#top) and ![shot](shot.png).",
		"[sibling](y.md?plain=1) [site](https://example.com/a.md) [anchor](#top) [abs](/docs/a.md)",
		"",
		"[ref]: ../guides/ref.md \"title\"",
		"[ref2]: ../guides/ref2.md",
		"[^1]: The footnote text is here.",
		"Paragraph text",
		"[prose]: continuation that is prose",
		"",
		"<!-- [hidden](../guides/x.md) -->",
		"<!--",
		"[hidden2](../guides/x.md)",
		"-->",
		"<div>",
		"[block](../guides/x.md)",
		"</div>",
		"",
		"[back](..\\guides\\x.md) [slash](../guides%2Fx.md) [out](../../../../etc/passwd) [space](../guides/a%20b.md)",
		"[![badge](img.png)](../guides/b.md) [a [b] c](../guides/x.md)",
		"`[code](../guides/x.md)` stays.",
		"[spaced](<../guides/a b.md>)",
		"",
		"```",
		"[fenced](../guides/x.md)",
		"```",
		"",
	}, "\n")
	files := map[string]string{
		"docs/handoffs/2026-11.md": src,
		"docs/handoffs/y.md":       "# Y\n",
	}
	texts := map[string]*Text{}
	for f, s := range files {
		texts[f] = NewText([]byte(s))
	}
	whole := func(file, to string) shape.Entry {
		return shape.Entry{ID: "e", To: to, From: []shape.Span{span(file, "1-"+strconv.Itoa(len(texts[file].Lines)))}}
	}
	main := whole("docs/handoffs/2026-11.md", "docs/other/handoffs/2026-11.md")
	m := &shape.Manifest{Entries: []shape.Entry{main, whole("docs/handoffs/y.md", "docs/other/handoffs/y.md")}}
	h := NewHealer(m, texts, func(to string) bool { return strings.HasPrefix(to, "docs/other/") })

	got, err := ComposeHealed(main, texts, h)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"# Handoff",
		"",
		"[guide](../../guides/x.md) and [root](../../../README.md#top) and ![shot](../../handoffs/shot.png).",
		"[sibling](y.md?plain=1) [site](https://example.com/a.md) [anchor](#top) [abs](/docs/a.md)",
		"",
		"[ref]: ../../guides/ref.md \"title\"",
		"[ref2]: ../../guides/ref2.md",
		"[^1]: The footnote text is here.",
		"Paragraph text",
		"[prose]: continuation that is prose",
		"",
		"<!-- [hidden](../guides/x.md) -->",
		"<!--",
		"[hidden2](../guides/x.md)",
		"-->",
		"<div>",
		"[block](../guides/x.md)",
		"</div>",
		"",
		"[back](..\\guides\\x.md) [slash](../guides%2Fx.md) [out](../../../../../etc/passwd) [space](<../../guides/a b.md>)",
		"[![badge](../../handoffs/img.png)](../../guides/b.md) [a [b] c](../../guides/x.md)",
		"`[code](../guides/x.md)` stays.",
		"[spaced](<../../guides/a b.md>)",
		"",
		"```",
		"[fenced](../guides/x.md)",
		"```",
		"",
	}, "\n")
	if string(got) != want {
		t.Fatalf("healed page:\n%s\nwant:\n%s", got, want)
	}

	// Outside an other/ folder, and for a partial range, nothing changes.
	plain := whole("docs/handoffs/2026-11.md", "docs/guides/z.md")
	if got, _ := ComposeHealed(plain, texts, h); string(got) != src {
		t.Fatalf("a target outside other/ changed:\n%s", got)
	}
	part := main
	part.From = []shape.Span{span("docs/handoffs/2026-11.md", "3")}
	if got, _ := ComposeHealed(part, texts, h); !strings.Contains(string(got), "(../guides/x.md)") {
		t.Fatalf("a partial range changed:\n%s", got)
	}
}

// TestHealProse checks that a line that looks like a link definition but
// is prose, a footnote or a lazy continuation stays as it is.
func TestHealProse(t *testing.T) {
	src := strings.Join([]string{
		"Paragraph text",
		"[a]: prose one",
		"[c]: prose two",
		"",
		"[^1]: The footnote",
		"[x]: lazy continuation",
		"",
		"Status:",
		"[x]: done",
		"[y]: pending",
		"",
		"[ok]: ../guides/ok.md",
		"[ok2]: ../guides/ok2.md 'title'",
		"[spaced]: ../guides/ok.md extra words",
		"",
		"`<!--` then [code](../guides/x.md) [link](../guides/y.md) `-->`",
		"[after](../guides/z.md)",
		"A [space link](foo bar.md) and [1](see below) and [t](../guides/t.md \"title\").",
		"[see [doc](../guides/b.md) here](../guides/c.md)",
		"",
	}, "\n")
	want := strings.Join([]string{
		"Paragraph text",
		"[a]: prose one",
		"[c]: prose two",
		"",
		"[^1]: The footnote",
		"[x]: lazy continuation",
		"",
		"Status:",
		"[x]: done",
		"[y]: pending",
		"",
		"[ok]: ../../guides/ok.md",
		"[ok2]: ../../guides/ok2.md 'title'",
		"[spaced]: ../guides/ok.md extra words",
		"",
		"`<!--` then [code](../../guides/x.md) [link](../../guides/y.md) `-->`",
		"[after](../../guides/z.md)",
		"A [space link](foo bar.md) and [1](see below) and [t](../../guides/t.md \"title\").",
		"[see [doc](../../guides/b.md) here](../guides/c.md)",
		"",
	}, "\n")
	texts := map[string]*Text{"docs/handoffs/n.md": NewText([]byte(src))}
	e := shape.Entry{ID: "e", To: "docs/other/handoffs/n.md", From: []shape.Span{span("docs/handoffs/n.md", "1-"+strconv.Itoa(len(texts["docs/handoffs/n.md"].Lines)))}}
	h := NewHealer(&shape.Manifest{Entries: []shape.Entry{e}}, texts, func(string) bool { return true })
	got, err := ComposeHealed(e, texts, h)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("healed page:\n%s\nwant:\n%s", got, want)
	}
}
