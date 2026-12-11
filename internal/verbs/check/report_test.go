package check

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestReport_FinishSortsAndCounts(t *testing.T) {
	r := NewReport("/p")
	r.Add(Finding{Code: "b.code", Severity: Error, Path: "b.md", Line: 1, Message: "m"})
	r.Add(Finding{Code: "z.code", Severity: Advisory, Path: "a.md", Line: 3, Message: "m"})
	r.Add(Finding{Code: "a.code", Severity: Error, Path: "a.md", Line: 3, Message: "m"})
	r.Add(Finding{Code: "c.code", Severity: Advisory, Path: "a.md", Line: 0, Message: "m"})
	r.Skip(Skipped{Path: "b.md", Line: 2, Code: "s", Reason: "r"})
	r.Skip(Skipped{Path: "a.md", Line: 9, Code: "s", Reason: "r"})
	r.Finish()

	var got []string
	for _, f := range r.Findings {
		got = append(got, f.Path+"|"+f.Code)
	}
	want := []string{"a.md|c.code", "a.md|a.code", "a.md|z.code", "b.md|b.code"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
	if r.Skipped[0].Path != "a.md" {
		t.Fatalf("skipped not sorted: %+v", r.Skipped)
	}
	if r.Summary != (Summary{Errors: 2, Advisories: 2}) {
		t.Fatalf("summary = %+v", r.Summary)
	}
}

func TestReport_WriteText(t *testing.T) {
	r := NewReport("/p")
	r.Add(Finding{Code: "index.missing", Severity: Advisory, Path: "engineering", Message: "no index"})
	r.Add(Finding{Code: "link.broken", Severity: Error, Path: "README.md", Line: 12, Message: "no such file: x.md"})
	r.Finish()
	var b bytes.Buffer
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if want := "README.md:12: error: link.broken: no such file: x.md\nengineering: advisory: index.missing: no index\n"; b.String() != want {
		t.Fatalf("text = %q, want %q", b.String(), want)
	}
}

func TestReport_WriteJSONEmpty(t *testing.T) {
	r := NewReport("/p")
	r.Finish()
	var b bytes.Buffer
	if err := r.WriteJSON(&b); err != nil {
		t.Fatal(err)
	}
	want := `{"schemaVersion":1,"root":"/p","findings":[],"skipped":[],"summary":{"errors":0,"advisories":0}}` + "\n"
	if b.String() != want {
		t.Fatalf("json = %s, want %s", b.String(), want)
	}
	var round map[string]any
	if err := json.Unmarshal(b.Bytes(), &round); err != nil {
		t.Fatal(err)
	}
}
