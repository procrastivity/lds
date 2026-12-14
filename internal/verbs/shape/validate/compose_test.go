package validate

import (
	"errors"
	"testing"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/shape"
)

func span(file, lines string) shape.Span {
	r, err := shape.ParseRange(lines)
	if err != nil {
		panic(err)
	}
	return shape.Span{File: file, Lines: r}
}

func TestCompose(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		title string
		from  []shape.Span
		want  string
	}{
		{
			name:  "a first heading alone at the shallowest level becomes H1",
			files: map[string]string{"a.md": "\n## A\ntext\n### B\n#### C\n"},
			from:  []shape.Span{span("a.md", "1-5")},
			want:  "\n# A\ntext\n## B\n### C\n",
		},
		{
			name:  "no promotion when a sibling heading is as shallow",
			files: map[string]string{"a.md": "## A\ntext\n## B\n"},
			from:  []shape.Span{span("a.md", "1-3")},
			want:  "## A\ntext\n## B\n",
		},
		{
			name:  "no promotion when the range starts with text",
			files: map[string]string{"a.md": "text\n## A\n"},
			from:  []shape.Span{span("a.md", "1-2")},
			want:  "text\n## A\n",
		},
		{
			name:  "one range",
			files: map[string]string{"a.md": "one\ntwo\nthree\n"},
			from:  []shape.Span{span("a.md", "2-3")},
			want:  "two\nthree\n",
		},
		{
			name:  "several ranges, two files",
			files: map[string]string{"a.md": "a1\na2\na3\n", "b.md": "b1\nb2\n"},
			from:  []shape.Span{span("a.md", "3"), span("b.md", "1-2"), span("a.md", "1")},
			want:  "a3\n\nb1\nb2\n\na1\n",
		},
		{
			name:  "last line with no newline",
			files: map[string]string{"a.md": "one\ntwo", "b.md": "three\n"},
			from:  []shape.Span{span("a.md", "2"), span("b.md", "1")},
			want:  "two\n\nthree\n",
		},
		{
			name:  "title shifts H1 down to H2",
			files: map[string]string{"a.md": "# A\ntext\n## B\n"},
			title: "T",
			from:  []shape.Span{span("a.md", "1-3")},
			want:  "# T\n\n## A\ntext\n### B\n",
		},
		{
			name:  "title shifts H3 up to H2",
			files: map[string]string{"a.md": "### A\n#### B\n"},
			title: "T",
			from:  []shape.Span{span("a.md", "1-2")},
			want:  "# T\n\n## A\n### B\n",
		},
		{
			name:  "shallowest over every range",
			files: map[string]string{"a.md": "### A\n", "b.md": "#### B\n"},
			title: "T",
			from:  []shape.Span{span("b.md", "1"), span("a.md", "1")},
			want:  "# T\n\n### B\n\n## A\n",
		},
		{
			name:  "title with no headings",
			files: map[string]string{"a.md": "text\n"},
			title: "T",
			from:  []shape.Span{span("a.md", "1")},
			want:  "# T\n\ntext\n",
		},
		{
			name:  "CRLF kept",
			files: map[string]string{"a.md": "# A\r\nx\r\n"},
			title: "T",
			from:  []shape.Span{span("a.md", "1-2")},
			want:  "# T\n\n## A\r\nx\r\n",
		},
		{
			name:  "code fence left alone",
			files: map[string]string{"a.md": "# A\n```\n# not a heading\n```\n"},
			title: "T",
			from:  []shape.Span{span("a.md", "1-4")},
			want:  "# T\n\n## A\n```\n# not a heading\n```\n",
		},
		{
			name:  "closing hashes and indentation kept",
			files: map[string]string{"a.md": "# A ##\n   ## B\n"},
			title: "T",
			from:  []shape.Span{span("a.md", "1-2")},
			want:  "# T\n\n## A ##\n   ### B\n",
		},
		{
			name:  "blockquote heading left alone",
			files: map[string]string{"a.md": "# A\n> # Q\n"},
			title: "T",
			from:  []shape.Span{span("a.md", "1-2")},
			want:  "# T\n\n## A\n> # Q\n",
		},
		{
			name:  "no title, no shift",
			files: map[string]string{"a.md": "# A\n"},
			from:  []shape.Span{span("a.md", "1")},
			want:  "# A\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			texts := map[string]*Text{}
			for f, data := range tt.files {
				texts[f] = NewText([]byte(data))
			}
			e := shape.Entry{ID: "e", From: tt.from, Title: tt.title}
			got, err := Compose(e, texts)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Fatalf("Compose = %q, want %q", got, tt.want)
			}
			// Parity: the range lines, the separators and the title lines.
			want := len(tt.from) - 1
			for _, s := range tt.from {
				want += s.Lines.Len()
			}
			if tt.title != "" {
				want += 2
			}
			if n := shape.CountLines(got); n != want {
				t.Fatalf("lines = %d, want %d", n, want)
			}
		})
	}
}

func TestCompose_Failures(t *testing.T) {
	texts := map[string]*Text{"a.md": NewText([]byte("# A\n###### F\n"))}
	for name, e := range map[string]shape.Entry{
		"no text":      {ID: "e", From: []shape.Span{span("b.md", "1")}},
		"past the end": {ID: "e", From: []shape.Span{span("a.md", "1-3")}},
		"past H6":      {ID: "e", Title: "T", From: []shape.Span{span("a.md", "1-2")}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Compose(e, texts); err == nil {
				t.Fatal("Compose did not fail")
			}
		})
	}
}

func TestCheckParity(t *testing.T) {
	if err := checkParity("e", []byte("a\nb"), 2); err != nil {
		t.Fatal(err)
	}
	err := checkParity("e", []byte("a\n"), 2)
	var lerr *ldserr.Error
	if !errors.As(err, &lerr) || lerr.Code != CodeParity {
		t.Fatalf("checkParity = %v, want %s", err, CodeParity)
	}
}

func TestCompose_NoPromotionWithSetext(t *testing.T) {
	data := "## Setext sib\n\ntext one\n\nOther title\n===========\n\nmore\n"
	texts := map[string]*Text{"a.md": NewText([]byte(data))}
	e := shape.Entry{ID: "x", To: "docs/x.md", From: []shape.Span{span("a.md", "1-8")}}
	got, err := Compose(e, texts)
	if err != nil || string(got) != data {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestComposeHealed_WholeFileIntoOtherIsNotPromoted(t *testing.T) {
	data := "## Name\ntext\n### Sub\n"
	texts := map[string]*Text{"a.md": NewText([]byte(data))}
	e := shape.Entry{ID: "x", To: "docs/other/a.md", From: []shape.Span{span("a.md", "1-3")}}
	h := &Healer{InOther: func(string) bool { return true }, Moved: map[string]string{}}
	got, err := ComposeHealed(e, texts, h)
	if err != nil || string(got) != data {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestCompose_Header(t *testing.T) {
	files := map[string]*Text{"a.md": NewText([]byte("| a | b |\n| - | - |\n| 1 | 2 |\n\n| 3 | 4 |\n"))}
	e := shape.Entry{ID: "e", To: "docs/e.md", From: []shape.Span{span("a.md", "5")}, Header: ptr(span("a.md", "1-2"))}
	got, err := Compose(e, files)
	if err != nil {
		t.Fatal(err)
	}
	if want := "| a | b |\n| - | - |\n| 3 | 4 |\n"; string(got) != want {
		t.Fatalf("Compose = %q, want %q", got, want)
	}
	e.Title = "T"
	if got, err = Compose(e, files); err != nil || string(got) != "# T\n\n| a | b |\n| - | - |\n| 3 | 4 |\n" {
		t.Fatalf("Compose with title = %q, %v", got, err)
	}
	e.Header = ptr(span("a.md", "1-9"))
	if _, err := Compose(e, files); err == nil {
		t.Fatal("a header past the end must fail")
	}
}

func ptr[T any](v T) *T { return &v }
