package markdown

import "testing"

func TestDestinations(t *testing.T) {
	cases := []struct {
		name, content string
		want          []string // the text of each destination, in order
	}{
		{"inline", "see [a](../x.md#h) now\n", []string{"../x.md#h"}},
		{"title is not in it", "[a](x.md \"see y.md\")\n", []string{"x.md"}},
		{"angle brackets", "[a](<x y.md>)\n", []string{"x y.md"}},
		{"definition", "[a]: ../x.md\n", []string{"../x.md"}},
		{"definition in a quote", "> [q]: ./x.md\n", []string{"./x.md"}},
		{"bare label", "[Note]:\nevidence/one.md\n", nil},
		{"code span before", "`c` [a](x.md)\n", []string{"x.md"}},
		{"fenced code", "```\n[a](x.md)\n```\n", nil},
		{"image", "![a](x.png)\n", nil},
		{"parenthesis in the target", "[a](x(1).md)\n", nil},
	}
	for _, c := range cases {
		p := Parse(c.content)
		var got []string
		for _, sp := range p.Destinations() {
			got = append(got, p.Lines[sp.Line-1][sp.Start:sp.End])
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: got %q, want %q", c.name, got, c.want)
			}
		}
	}
}
