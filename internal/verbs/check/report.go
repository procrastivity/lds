package check

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
)

// SchemaVersion is the version of the --json payload.
const SchemaVersion = 1

// Severity is a finding's weight. Only an error fails the run.
type Severity string

const (
	// Error findings fail the run.
	Error Severity = "error"
	// Advisory findings never fail the run.
	Advisory Severity = "advisory"
)

// Finding is one problem in one file. Path is relative to the project root,
// with forward slashes. Line is 1-based, or 0 when the finding is about the
// whole file.
type Finding struct {
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
	Path     string   `json:"path"`
	Line     int      `json:"line"`
	Message  string   `json:"message"`

	// fixable is true when lds check --fix can repair the finding.
	fixable bool
}

// Skipped is a construct that check did not examine, with the reason.
type Skipped struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

// Summary counts the findings by severity.
type Summary struct {
	Errors     int `json:"errors"`
	Advisories int `json:"advisories"`
}

// Report is the result of one check run, and the --json payload.
type Report struct {
	SchemaVersion int       `json:"schemaVersion"`
	Root          string    `json:"root"`
	Findings      []Finding `json:"findings"`
	Skipped       []Skipped `json:"skipped"`
	Summary       Summary   `json:"summary"`
	// Fixed lists the changes that --fix made. It is omitted when no fix
	// ran or --fix changed nothing.
	Fixed []Fixed `json:"fixed,omitempty"`
}

// NewReport returns an empty report for root.
func NewReport(root string) *Report {
	return &Report{
		SchemaVersion: SchemaVersion,
		Root:          root,
		Findings:      []Finding{},
		Skipped:       []Skipped{},
	}
}

// Add records a finding.
func (r *Report) Add(f Finding) {
	r.Findings = append(r.Findings, f)
}

// Skip records a skipped construct.
func (r *Report) Skip(s Skipped) {
	r.Skipped = append(r.Skipped, s)
}

// Finish sorts the findings and the skips by path, line and code, and
// computes the summary.
func (r *Report) Finish() {
	sort.SliceStable(r.Findings, func(i, j int) bool {
		a, b := r.Findings[i], r.Findings[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Code < b.Code
	})
	sort.SliceStable(r.Skipped, func(i, j int) bool {
		a, b := r.Skipped[i], r.Skipped[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Code < b.Code
	})
	r.Summary = Summary{}
	for _, f := range r.Findings {
		if f.Severity == Error {
			r.Summary.Errors++
		} else {
			r.Summary.Advisories++
		}
	}
}

// WriteText writes one "path:line: severity: code: message" line for each
// finding. A whole-file finding omits the line number.
func (r *Report) WriteText(w io.Writer) error {
	for _, f := range r.Findings {
		where := f.Path
		if f.Line != 0 {
			where = fmt.Sprintf("%s:%d", f.Path, f.Line)
		}
		if _, err := fmt.Fprintf(w, "%s: %s: %s: %s\n", where, f.Severity, f.Code, f.Message); err != nil {
			return err
		}
	}
	return nil
}

// WriteSkipped writes one "path:line: skipped: code: reason" line for each
// skipped construct. The verb writes these to stderr under --verbose.
func (r *Report) WriteSkipped(w io.Writer) error {
	for _, s := range r.Skipped {
		if _, err := fmt.Fprintf(w, "%s:%d: skipped: %s: %s\n", s.Path, s.Line, s.Code, s.Reason); err != nil {
			return err
		}
	}
	return nil
}

// WriteJSON writes the report as one JSON value.
func (r *Report) WriteJSON(w io.Writer) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(b))
	return err
}
