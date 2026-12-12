package surveyverb

import (
	"slices"
	"testing"
)

func TestStemCitations(t *testing.T) {
	stems := map[string]string{
		"DECISIONS":     "docs/DECISIONS.md",
		"RUNBOOK":       "ops/RUNBOOK.md",
		"ARCHITECTURE":  "docs/ARCHITECTURE.md",
		"RELEASE_NOTES": "docs/RELEASE_NOTES.md",
		"ADR-INDEX":     "docs/ADR-INDEX.md",
		"UPDATES":       "docs/UPDATES.md",
		"MIGRATIONS":    "docs/MIGRATIONS.md",
		"ENCODING":      "docs/ENCODING.md",
		"CONFIG_FILE":   "docs/CONFIG_FILE.md",
	}
	cases := []struct {
		line string
		want []string
	}{
		{"// DECISIONS §5.3", []string{"docs/DECISIONS.md"}},
		{"// DECISIONS § 5", []string{"docs/DECISIONS.md"}},
		{"// §5.3 of DECISIONS", []string{"docs/DECISIONS.md"}},
		{"// § 5 DECISIONS", []string{"docs/DECISIONS.md"}},
		{"// RUNBOOK ¶4", []string{"ops/RUNBOOK.md"}},
		{"// RUNBOOK ¶¶ 2-3", []string{"ops/RUNBOOK.md"}},
		{"// DECISIONS D12", []string{"docs/DECISIONS.md"}},
		{"// DECISIONS ADR-3", []string{"docs/DECISIONS.md"}},
		{"// DECISIONS (R-7)", []string{"docs/DECISIONS.md"}},
		{"// D12 in DECISIONS", []string{"docs/DECISIONS.md"}},
		{"// DECISIONS, section 4", []string{"docs/DECISIONS.md"}},
		{"// DECISIONS Entry 7", []string{"docs/DECISIONS.md"}},
		{"// step 3 of RUNBOOK", []string{"ops/RUNBOOK.md"}},
		{"// subsection 4 of DECISIONS", []string{"docs/DECISIONS.md"}},
		{"// §5 in DECISIONS", []string{"docs/DECISIONS.md"}},
		{"// §5 of DECISIONS", []string{"docs/DECISIONS.md"}},
		{"// D12 of DECISIONS", []string{"docs/DECISIONS.md"}},
		{"// ADR-3 in DECISIONS", []string{"docs/DECISIONS.md"}},
		// Closing marks and brackets after the stem, and gaps before it.
		{"// `DECISIONS` §5.3", []string{"docs/DECISIONS.md"}},
		{`// "DECISIONS" D12`, []string{"docs/DECISIONS.md"}},
		{"// (DECISIONS) §2", []string{"docs/DECISIONS.md"}},
		{"// [DECISIONS] §2", []string{"docs/DECISIONS.md"}},
		{"// see: ARCHITECTURE", []string{"docs/ARCHITECTURE.md"}},
		{"// [D12] DECISIONS", []string{"docs/DECISIONS.md"}},
		{"// see **ARCHITECTURE**", []string{"docs/ARCHITECTURE.md"}},
		{"// DECISIONS item 2", []string{"docs/DECISIONS.md"}},
		{"// DECISIONS rule 5", []string{"docs/DECISIONS.md"}},
		{"// see ARCHITECTURE", []string{"docs/ARCHITECTURE.md"}},
		{"// See ARCHITECTURE for more", []string{"docs/ARCHITECTURE.md"}},
		{"// per DECISIONS, entry 7", []string{"docs/DECISIONS.md"}},
		{"// from DECISIONS", []string{"docs/DECISIONS.md"}},
		{"// under RUNBOOK", []string{"ops/RUNBOOK.md"}},
		{"// according to RUNBOOK", []string{"ops/RUNBOOK.md"}},
		{"// see `ARCHITECTURE`", []string{"docs/ARCHITECTURE.md"}},
		{"// see RELEASE_NOTES", []string{"docs/RELEASE_NOTES.md"}},
		{"// ADR-INDEX §2", []string{"docs/ADR-INDEX.md"}},
		{"// see DECISIONS and RUNBOOK ¶4", []string{"docs/DECISIONS.md", "ops/RUNBOOK.md"}},
		{"// DECISIONS §5.", []string{"docs/DECISIONS.md"}},
		// No hint.
		{"// (DECISIONS)", nil},
		{`db.Exec("DELETE FROM users")`, nil},
		{"const MIGRATIONS = 4", nil},
		{"// in UPDATES mode", nil},
		{"// in DECISIONS", nil},
		{"// the DECISIONS", nil},
		// An "in" after a section word does not count, and "of" does.
		{"// step 3 in UPDATES mode", nil},
		{"// rule 5 in CONFIG_FILE", nil},
		{"// step 3 in RUNBOOK", nil},
		{"// rule 5 of CONFIG_FILE", []string{"docs/CONFIG_FILE.md"}},
		// SQL and all-capital words are not hints.
		{"SELECT * FROM MIGRATIONS", nil},
		{"DELETE FROM MIGRATIONS WHERE id = 1", nil},
		{"// STEP 3 DECISIONS", nil},
		{"// DECISIONS STEP 3", nil},
		{"// DECISIONS OF", nil},
		// A token that looks like an ID but is an encoding or a hash.
		{"// SHA256 in ENCODING", nil},
		{"// ENCODING UTF8", nil},
		{"// ENCODING BASE64", nil},
		// "-" is a token character.
		{"// DECISIONS-§5", nil},
		// Lower case, or mixed case.
		{"// decisions §5", nil},
		{"// Decisions §5", nil},
		{"// see decisions", nil},
		// A file name belongs to the base-name rule.
		{"// DECISIONS.md D12", nil},
		{"// see docs/DECISIONS.md", nil},
		{"// see DECISIONS/", nil},
		{"// see x_DECISIONS", nil},
		{"// see DECISIONS_V2", nil},
		// A hint that is not next to the stem.
		{"// see the plan; DECISIONS is long", nil},
		{"// DECISIONS is long, section 4", nil},
		{"// seen DECISIONS", nil},
	}
	for _, c := range cases {
		got := stemCitations([]byte(c.line), stems)
		if !slices.Equal(got, c.want) {
			t.Errorf("%q = %v, want %v", c.line, got, c.want)
		}
	}
}

func TestStemTargets(t *testing.T) {
	md := []string{
		"docs/DECISIONS.md", "docs/RUNBOOK.md", "old/RUNBOOK.md", "docs/Plans.md", "docs/SHORT.md",
		"docs/README.md", "docs/RELEASE_NOTES.md", "docs/ADR-INDEX.md", "docs/Release_Notes_2.md", "docs/UPPER.md", "docs/upper.md",
		"docs/MANAGED.md", "docs/D12-NOTES.md", "docs/1ABCDEF.md",
	}
	cite := slices.DeleteFunc(slices.Clone(md), func(p string) bool { return p == "docs/MANAGED.md" })
	got := stemTargets(md, cite)
	want := map[string]string{
		"DECISIONS":     "docs/DECISIONS.md",
		"RELEASE_NOTES": "docs/RELEASE_NOTES.md",
		"ADR-INDEX":     "docs/ADR-INDEX.md",
		"D12-NOTES":     "docs/D12-NOTES.md",
	}
	if len(got) != len(want) {
		t.Fatalf("stemTargets = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("stemTargets[%q] = %q, want %q", k, got[k], v)
		}
	}
}

func TestRun_StemCitations(t *testing.T) {
	dir := repo(t, map[string]string{
		"docs/DECISIONS.md":       "d\n",
		"docs/MANAGED.md":         "m\n",
		"src/app.go":              "package app\n\nvar x = 1 // DECISIONS §5.3\n// see MANAGED\n",
		"src/other.go":            "// per DECISIONS, entry 7\n// DECISIONS D12\n",
		"src/plain.go":            "// (DECISIONS)\n",
		"src/app_test.go":         "// DECISIONS §5.3\n",
		"testdata/fixture.txt":    "see DECISIONS\n",
		"scripts/run.sh":          "# DECISIONS.md and DECISIONS §1\n",
		"ci/job.yml":              "name: see DECISIONS\n",
		"docs/guide/lowercase.md": "decisions §5\n",
	})
	if _, err := Run(Options{Cwd: dir}); err != nil {
		t.Fatal(err)
	}
	got := load(t, dir).Files["docs/DECISIONS.md"].CitedBy
	want := []string{"ci/job.yml:1", "scripts/run.sh:1", "src/app.go:3", "src/other.go:1"}
	if !slices.Equal(got, want) {
		t.Errorf("cited_by = %v, want %v", got, want)
	}
}
