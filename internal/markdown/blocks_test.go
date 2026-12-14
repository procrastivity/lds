package markdown

import (
	"reflect"
	"testing"
)

func TestCodeBlocks(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		want          []CodeBlock
	}{
		{"none", "Text\n", nil},
		{"closed fence", "Text\n```sh\na\nb\n```\n", []CodeBlock{{Start: 2, Lines: 2, Fenced: true}}},
		{"empty fence", "~~~\n~~~\n", []CodeBlock{{Start: 1, Lines: 0, Fenced: true}}},
		{"unclosed fence", "```\na\nb\nc\n", []CodeBlock{{Start: 1, Lines: 3, Fenced: true}}},
		{"indented with inner blank", "Para\n\n    a\n\n    b\n\nAfter\n", []CodeBlock{{Start: 3, Lines: 3}}},
		{"indented trailing blank", "Para\n\n    a\n    b\n\n", []CodeBlock{{Start: 3, Lines: 2}}},
		{"front matter is not code", "---\na: 1\n---\nText\n", nil},
		{"fence in list item", "- item\n\n  ```\n  x\n  ```\n", []CodeBlock{{Start: 3, Lines: 1, Fenced: true}}},
		{"two blocks in order", "    a\n\n```\nb\n```\n", []CodeBlock{{Start: 1, Lines: 1}, {Start: 3, Lines: 1, Fenced: true}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Parse(tc.content).CodeBlocks(); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("CodeBlocks() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestTables(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		want          []Table
	}{
		{"none", "a | b\n", nil},
		{"basic", "| a | b |\n| --- | :-: |\n| 1 | 2 |\n| 3 | 4 |\n\nText\n", []Table{{Start: 1, Rows: 2}}},
		{"no outer pipes", "a | b\n--- | ---\n1 | 2\n", []Table{{Start: 1, Rows: 1}}},
		{"header only", "| a |\n| --- |\n", []Table{{Start: 1, Rows: 0}}},
		{"cell count mismatch", "| a | b |\n| --- |\n| 1 | 2 |\n", nil},
		{"setext is not a table", "a | b\n---\n", nil},
		{"pipe in code span", "| a | `x|y` |\n| --- | --- |\n| 1 | `p|q` |\n", []Table{{Start: 1, Rows: 1}}},
		{"escaped pipe", "| a | b \\| c |\n| --- | --- |\n| 1 | 2 |\n", []Table{{Start: 1, Rows: 1}}},
		{"in fence", "```\n| a |\n| --- |\n| 1 |\n```\n", nil},
		{"in blockquote", "> | a |\n> | --- |\n> | 1 |\n", []Table{{Start: 1, Rows: 1}}},
		{"row without pipe ends", "| a |\n| --- |\n| 1 |\nplain\n| 2 |\n", []Table{{Start: 1, Rows: 1}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Parse(tc.content).Tables(); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Tables() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestLists(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		want          []List
	}{
		{"none", "Text\n", nil},
		{"flat", "- a\n- b\n- c\n", []List{{Start: 1, Items: 3, End: 3}}},
		{"ordered", "1. a\n2. b\n10. c\n", []List{{Start: 1, Items: 3, End: 3}}},
		{"loose", "- a\n\n- b\n\n- c\n\n", []List{{Start: 1, Items: 3, End: 5}}},
		{"continuation", "- a\n- b\n  more\n", []List{{Start: 1, Items: 2, End: 3}}},
		{"lazy continuation", "- a\nlazy\n- b\nlazy\n", []List{{Start: 1, Items: 2, End: 4}}},
		{"nested counts separately", "- a\n  - x\n  - y\n- b\n", []List{{Start: 1, Items: 2, End: 4}, {Start: 2, Items: 2, End: 3}}},
		{"ordered with nested bullets", "1. a\n   - x\n2. b\n   - y\n", []List{{Start: 1, Items: 2, End: 4}, {Start: 2, Items: 1, End: 2}, {Start: 4, Items: 1, End: 4}}},
		{"marker change starts a new list", "- a\n- b\n+ c\n", []List{{Start: 1, Items: 2, End: 2}, {Start: 3, Items: 1, End: 3}}},
		{"paragraph after blank ends", "- a\n\nPara\n\n- b\n", []List{{Start: 1, Items: 1, End: 1}, {Start: 5, Items: 1, End: 5}}},
		{"heading ends", "- a\n# H\n- b\n", []List{{Start: 1, Items: 1, End: 1}, {Start: 3, Items: 1, End: 3}}},
		{"thematic break is not an item", "- a\n* * *\n- b\n", []List{{Start: 1, Items: 1, End: 1}, {Start: 3, Items: 1, End: 3}}},
		{"fence in item stays", "- a\n- b\n\n  ```\n  - not\n  ```\n", []List{{Start: 1, Items: 2, End: 6}}},
		{"fence at column 0 ends", "- a\n```\nx\n```\n- b\n", []List{{Start: 1, Items: 1, End: 1}, {Start: 5, Items: 1, End: 5}}},
		{"in fence is not a list", "```\n- a\n- b\n```\n", nil},
		{"hyphenated word is not an item", "-a\n-b\n", nil},
		{"empty item", "-\n- b\n", []List{{Start: 1, Items: 2, End: 2}}},
		{"blockquote list", "> - a\n> - b\n", []List{{Start: 1, Items: 2, End: 2}}},
		{"indented continuation after blank", "- a\n\n  more\n\nPara\n", []List{{Start: 1, Items: 1, End: 3}}},
		{"code in an item stays", "Para\n\n- a\n\n\n        code\n", []List{{Start: 3, Items: 1, End: 6}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Parse(tc.content).Lists(); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Lists() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestOrphanRows(t *testing.T) {
	tests := []struct {
		name, text string
		want       []int
	}{
		{"normal", "| a | b |\n| - | - |\n| 1 | 2 |\n", nil},
		{"header only", "| a | b |\n| - | - |\n", nil},
		{"split", "| a | b |\n| - | - |\n| 1 | 2 |\n\n| 3 | 4 |\n| 5 | 6 |\n", []int{5}},
		{"two tables", "| a | b |\n| - | - |\n| 1 | 2 |\n\n| c | d |\n| - | - |\n| 3 | 4 |\n", nil},
		{"fenced", "```\n| a | b |\n| - | - |\n\n| 3 | 4 |\n```\n", nil},
		{"text after", "| a | b |\n| - | - |\n| 1 | 2 |\n\ntext | more\n", nil},
		{"page start", "| 3 | 4 |\n| 5 | 6 |\n\ntext\n", []int{1}},
		{"after heading", "# T\n| 3 | 4 |\n| 5 | 6 |\n", []int{2}},
		{"after prose", "text\n\n| 3 | 4 |\n", []int{3}},
		{"html comment", "<!-- lds: example\n| 3 | 4 |\n| 5 | 6 |\n-->\n\n| 7 | 8 |\n", []int{6}},
		{"one-line comment", "<!-- | 3 | 4 | -->\n", nil},
		{"quoted", "> | 3 | 4 |\n", []int{1}},
		{"unclosed inline comment", "text <!-- note\n\n| 3 | 4 |\n", []int{3}},
		{"empty comment", "<!-->\n\n| 3 | 4 |\n", []int{3}},
		{"dash empty comment", "<!--->\n\n| 3 | 4 |\n", []int{3}},
		{"inline comment closed", "text <!-- | 3 | 4 | -->\n\n| 5 | 6 |\n", []int{3}},
		{"indented block comment", "  <!-- note\n| 3 | 4 |\n-->\n", nil},
		{"quoted block comment", "> <!-- note\n> | 3 | 4 |\n> -->\n", nil},
		{"cell count mismatch", "| a | b |\n| - |\n| 1 | 2 |\n", []int{1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Parse(tt.text).OrphanRows()
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("OrphanRows = %v, want %v", got, tt.want)
			}
		})
	}
}
