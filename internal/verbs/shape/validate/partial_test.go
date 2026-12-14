package validate

import (
	"strings"
	"testing"
)

// withAlias adds an aliases line to an entry that entry rendered.
func withAlias(e, alias string) string {
	return e + "    aliases: [" + alias + "]\n"
}

func TestAnalyze_PartialAliases(t *testing.T) {
	const log = "# Log\n\n## D1: One\nText.\n\n## D2: Two\nText.\n\n## D3: Three\nText.\n\n## Other\nText.\n"
	one := func() string { return entry("one", "engineering/specs/one.md", "", "log.md:3-4") }
	two := func() string { return entry("two", "engineering/specs/two.md", "", "log.md:6-7") }
	three := func() string { return entry("three", "engineering/specs/three.md", "", "log.md:9-10") }
	other := func() string { return entry("other", "engineering/specs/other.md", "", "log.md:12-13") }
	head := entry("head", "engineering/specs/head.md", "", "log.md:1-2")
	tests := []struct {
		name    string
		body    string
		skip    []string
		missing []string
	}{
		{"all aliased", withAlias(head, "X") + withAlias(one(), "D1") + withAlias(two(), "D2") + withAlias(three(), "D3") + withAlias(other(), "O"), nil, nil},
		{"none aliased", head + one() + two() + three() + other(), nil, nil},
		{"some aliased", head + withAlias(one(), "D1") + two() + three() + other(), nil, []string{"two", "three"}},
		{"alias with other digits", head + withAlias(one(), "D001") + two() + other(), []string{"log.md:9-10"}, []string{"two"}},
		{"different patterns", head + withAlias(one(), "R1") + two() + three() + other(), nil, nil},
		{"entry without ID heading", head + withAlias(one(), "D1") + other(), []string{"log.md:6-10"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := fixture{recorded: map[string]string{"log.md": log}, body: entries(tt.body) + excluded(tt.skip...)}.analyze(t)
			var got *Finding
			for i, f := range r.Findings {
				if f.Code != CodeAliasPartial {
					t.Fatalf("unexpected finding %+v", f)
				}
				got = &r.Findings[i]
			}
			if r.Errors() != 0 || FindingsError(r) != nil {
				t.Fatalf("run fails: %+v", r.Findings)
			}
			if tt.missing == nil {
				if got != nil {
					t.Fatalf("finding = %+v", *got)
				}
				return
			}
			if got == nil || got.Severity != SeverityAdvisory || !strings.Contains(got.Message, "log.md") ||
				!strings.HasSuffix(strings.SplitN(got.Message, ": ", 3)[2], strings.Join(tt.missing, ", ")+"; give each its former ID in aliases, or leave the aliases out of all of them") {
				t.Fatalf("finding = %+v", got)
			}
		})
	}
}
