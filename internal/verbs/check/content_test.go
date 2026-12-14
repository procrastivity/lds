package check

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestContent_Fixtures(t *testing.T) {
	vision := "engineering/product/vision.md"
	overview := "engineering/architecture/overview.md"
	tests := []struct {
		fixture string
		want    []findingKey
	}{
		{"content-markers", []findingKey{
			{vision, 3, Error, codeContentPlaceholder},
			{vision, 13, Error, codeContentGuidance},
			{vision, 15, Error, codeContentGuidance},
			{vision, 21, Advisory, codeContentTODO},
		}},
		{"content-sizes", []findingKey{
			{overview, 8, Advisory, codeSizeCodeBlock},
			{overview, 18, Advisory, codeSizeTable},
			{overview, 26, Advisory, codeSizeList},
		}},
		{"content-user-ref", []findingKey{
			{"docs/reference/config.md", 0, Advisory, codeUserRefNoEngineering},
			{"docs/reference/nested/orphan.md", 0, Advisory, codeUserRefNoEngineering},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			r := runFixture(t, tt.fixture, nil)
			if got := findingKeys(r); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("findings =\n%+v\nwant\n%+v\nall: %+v", got, tt.want, r.Findings)
			}
		})
	}
}

func TestContent_Messages(t *testing.T) {
	msgs := map[string]string{}
	for _, fixture := range []string{"content-markers", "content-sizes"} {
		for _, f := range runFixture(t, fixture, nil).Findings {
			msgs[f.Code] = f.Message
		}
	}
	want := map[string]string{
		codeContentPlaceholder: "unfilled template placeholder {{project_name}}, {{ owner }}, {{owner}}",
		codeSizeCodeBlock:      "code block: 3 lines (threshold 3); consider an appendix",
		codeSizeTable:          "table: 2 rows (threshold 2); consider an appendix",
		codeSizeList:           "list: 3 items (threshold 3); consider an appendix",
	}
	for code, w := range want {
		if msgs[code] != w {
			t.Errorf("%s message = %q, want %q", code, msgs[code], w)
		}
	}
}

// TestContent_DefaultThresholds checks that the content-sizes page, which
// trips thresholds of 3, 2 and 3, is clean at the defaults of 50, 20 and
// 10.
func TestContent_DefaultThresholds(t *testing.T) {
	r := runFixture(t, "content-sizes", func(root string) {
		cfg := filepath.Join(root, ".lds", "config.yaml")
		data, err := os.ReadFile(cfg)
		if err != nil {
			t.Fatal(err)
		}
		i := strings.Index(string(data), "thresholds:")
		if err := os.WriteFile(cfg, data[:i], 0o644); err != nil {
			t.Fatal(err)
		}
	})
	if got := findingKeys(r); len(got) != 0 {
		t.Fatalf("findings = %+v, want none", got)
	}
}

// TestContent_UserReferenceOff checks that the user reference rule does
// nothing when the user track is unset or the reference layer is skipped.
func TestContent_UserReferenceOff(t *testing.T) {
	for name, edit := range map[string]func(string) string{
		"no user track": func(s string) string {
			return strings.Replace(s, "  user: docs\n", "", 1)
		},
		"reference skipped": func(s string) string {
			return strings.Replace(s, "{template: reference-cli}", "skip", 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := runFixture(t, "content-user-ref", func(root string) {
				cfg := filepath.Join(root, ".lds", "config.yaml")
				data, err := os.ReadFile(cfg)
				if err != nil {
					t.Fatal(err)
				}
				out := edit(string(data))
				if out == string(data) {
					t.Fatal("config edit changed nothing")
				}
				if err := os.WriteFile(cfg, []byte(out), 0o644); err != nil {
					t.Fatal(err)
				}
			})
			for _, f := range r.Findings {
				if f.Code == codeUserRefNoEngineering {
					t.Fatalf("finding %+v, want no %s", f, codeUserRefNoEngineering)
				}
			}
		})
	}
}

func TestContent_SplitTable(t *testing.T) {
	r := runFixture(t, "content-split-table", nil)
	want := []findingKey{{"engineering/architecture/overview.md", 36, Advisory, codeContentSplitTable}}
	if got := findingKeys(r); !reflect.DeepEqual(got, want) {
		t.Fatalf("findings = %+v, want %+v", got, want)
	}
}
