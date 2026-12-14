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
				!strings.HasSuffix(strings.SplitN(got.Message, ": ", 3)[2], strings.Join(tt.missing, ", ")+". Give each entry that code or commits cite by this ID its former ID in aliases.") {
				t.Fatalf("finding = %+v", got)
			}
		})
	}
}

func TestIDPattern(t *testing.T) {
	tests := []struct{ in, want string }{
		{"### ADR-0003: x", "adr#"},
		{"**D4.** x", "d#"},
		{"## Decision 12: x", "decision#"},
		{"## D12\u2014Use Go", "d#"},
		{"| 1 | Done |", "#"},
		{"- D4: x", "d#"},
		{"[D12](#d12) Use", "d#"},
		{"## 2024-01-05 x", "#-#-#"},
		{"## Overview", ""},
		{"d12", "d#"},
		{"ADR 0003", "adr#"},
		{"D-12", "d#"},
		{"D 12", "d#"},
		{"ADR-0003", "adr#"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := idPattern(tt.in); got != tt.want {
			t.Errorf("idPattern(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestAnalyze_PartialAliasesBlankStartAndStale(t *testing.T) {
	const log = "# Log\n\n## D1: One\nText.\n\n\n\n## D2: Two\nText.\n"
	body := entries(entry("head", "engineering/specs/head.md", "", "log.md:1-2")+
		withAlias(entry("one", "engineering/specs/one.md", "", "log.md:3-4"), "D1")+
		entry("two", "engineering/specs/two.md", "", "log.md:5-9")) + excluded()
	r := fixture{recorded: map[string]string{"log.md": log}, body: body}.analyze(t)
	if len(r.Findings) != 1 || r.Findings[0].Code != CodeAliasPartial || !strings.Contains(r.Findings[0].Message, ": two.") {
		t.Fatalf("findings = %+v", r.Findings)
	}
	// A stale source has no text, so the check skips it.
	r = fixture{recorded: map[string]string{"log.md": log}, disk: map[string]string{"log.md": log + "more\n"}, body: body}.analyze(t)
	for _, f := range r.Findings {
		if f.Code == CodeAliasPartial {
			t.Fatalf("finding on a stale source: %+v", f)
		}
	}
}
