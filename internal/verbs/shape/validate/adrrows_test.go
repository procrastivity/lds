package validate

import (
	"fmt"
	"strings"
	"testing"
)

func TestAnalyze_ADREveryRow(t *testing.T) {
	// log has seven rows, D1 to D7, of two lines each, from line 3.
	var log strings.Builder
	log.WriteString("# Log\n\n")
	for n := 1; n <= 7; n++ {
		fmt.Fprintf(&log, "## D%d: Row\nText.\n", n)
	}
	head := entry("head", "engineering/specs/head.md", "", "log.md:1-2")
	row := func(n int, to string) string {
		start := 3 + 2*(n-1)
		return withAlias(entry(fmt.Sprintf("d%d", n), to, "", fmt.Sprintf("log.md:%d-%d", start, start+1)), fmt.Sprintf("D%d", n))
	}
	adr := func(n int) string { return row(n, fmt.Sprintf("engineering/decisions/%04d-row-%d.md", n, n)) }
	spec := func(n int) string { return row(n, fmt.Sprintf("engineering/specs/row-%d.md", n)) }
	rows := func(kinds string) string {
		b := head
		for i, k := range kinds {
			if k == 'a' {
				b += adr(i + 1)
			} else {
				b += spec(i + 1)
			}
		}
		return b
	}
	tests := []struct {
		name  string
		kinds string
		skip  string
		want  int
	}{
		{"seven ADRs", "aaaaaaa", "", 7},
		{"five ADRs", "aaaaa", "log.md:13-16", 5},
		{"four ADRs", "aaaa", "log.md:11-16", 0},
		{"one row to a spec", "aaasaaa", "", 0},
		{"no ADR", "sssssss", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var skip []string
			if tt.skip != "" {
				skip = append(skip, tt.skip)
			}
			r := fixture{recorded: map[string]string{"log.md": log.String()}, body: entries(rows(tt.kinds)) + excluded(skip...)}.analyze(t)
			var got []Finding
			for _, f := range r.Findings {
				if f.Code != CodeADREveryRow {
					t.Fatalf("unexpected finding %+v", f)
				}
				got = append(got, f)
			}
			if r.Errors() != 0 || FindingsError(r) != nil {
				t.Fatalf("run fails: %+v", r.Findings)
			}
			if tt.want == 0 {
				if len(got) != 0 {
					t.Fatalf("findings = %+v", got)
				}
				return
			}
			if len(got) != 1 || got[0].Severity != SeverityAdvisory || got[0].Path != ".lds/shape/manifest.yaml" ||
				!strings.HasPrefix(got[0].Message, fmt.Sprintf("source log.md: all %d entries with former IDs like D1 go to the decisions folder.", tt.want)) {
				t.Fatalf("findings = %+v", got)
			}
		})
	}
}

func TestAnalyze_ADREveryRowByPattern(t *testing.T) {
	// The D rows all go to ADRs. The R rows go to specs, so they do not
	// hide the D rows.
	var log strings.Builder
	log.WriteString("# Log\n\n")
	var body string
	body += entry("head", "engineering/specs/head.md", "", "log.md:1-2")
	line := 3
	for n := 1; n <= 5; n++ {
		fmt.Fprintf(&log, "## D%d: Row\nText.\n", n)
		body += withAlias(entry(fmt.Sprintf("d%d", n), fmt.Sprintf("engineering/decisions/%04d-d-%d.md", n, n), "", fmt.Sprintf("log.md:%d-%d", line, line+1)), fmt.Sprintf("D%d", n))
		line += 2
	}
	for n := 1; n <= 5; n++ {
		fmt.Fprintf(&log, "## R%d: Row\nText.\n", n)
		body += withAlias(entry(fmt.Sprintf("r%d", n), fmt.Sprintf("engineering/specs/r-%d.md", n), "", fmt.Sprintf("log.md:%d-%d", line, line+1)), fmt.Sprintf("R%d", n))
		line += 2
	}
	r := fixture{recorded: map[string]string{"log.md": log.String()}, body: entries(body) + excluded()}.analyze(t)
	if len(r.Findings) != 1 || r.Findings[0].Code != CodeADREveryRow || !strings.Contains(r.Findings[0].Message, "like D1") {
		t.Fatalf("findings = %+v", r.Findings)
	}
}
