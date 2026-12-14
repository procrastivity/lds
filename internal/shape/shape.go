// Package shape holds the shape manifest, .lds/shape/manifest.yaml: the
// sources that `lds shape scan` records, and the entries and exclusions
// that place each source line in a page or leave it out (brief, decision
// 5). It parses and encodes the manifest, parses line ranges, and splits
// a source into lines.
//
// Parse checks only the manifest's own form. The checks across entries,
// sources and the project (duplicate ids, overlaps, coverage, targets,
// ranges past the end of a source) belong to `lds shape validate`.
package shape

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/procrastivity/lds/internal/project"
)

// Dir is the shape workspace below the project root.
const Dir = project.MarkerDir + "/shape"

// File is the shape manifest's path below the project root.
const File = Dir + "/manifest.yaml"

// Version is the format for new routes. Extract upgrades version 1.
const Version = 2

// MaxSourceBytes is the largest source file that the shape verbs read:
// 1 MiB (shape plan, item C).
const MaxSourceBytes = 1 << 20

// CodeManifestInvalid is the failure for a shape manifest that does not
// read, does not parse, or does not have the form of a manifest.
const CodeManifestInvalid = "validation.shape-manifest"

// The values of an entry's confidence.
const (
	ConfidenceHigh   = "high"
	ConfidenceMedium = "medium"
	ConfidenceLow    = "low"
)

// Confidences lists the confidence values, from high to low.
var Confidences = []string{ConfidenceHigh, ConfidenceMedium, ConfidenceLow}

// Manifest is a parsed shape manifest.
type Manifest struct {
	Version int
	Route   string
	// Sources maps each source path, relative to the project root, to its
	// recorded hash and line count.
	Sources  map[string]Source
	Entries  []Entry
	Excluded []Exclusion
}

// Source is what scan recorded for one source file.
type Source struct {
	// SHA256 is the lowercase hex sha256 of the file's raw bytes.
	SHA256 string
	// Lines is the file's line count (see CountLines).
	Lines int
	// Line is the manifest line of the source's key, or 0 for a source
	// that was not parsed from a file.
	Line int
}

// Entry places source ranges in one target page.
type Entry struct {
	ID string
	// From lists the ranges, in the order the page joins them.
	From []Span
	// Header is optional. Its lines come before the first range in the
	// page, so that a table that the ranges split keeps its header row.
	// The lines also belong to the entry that owns them.
	Header *Span
	// To is the target page, relative to the project root.
	To string
	// Title is the page's H1 title, or "" when the entry has none.
	Title      string
	Confidence string
	Reason     string
	// Aliases are the former IDs of the page, such as D12. They are
	// optional.
	Aliases []string
	// Line is the manifest line where the entry starts.
	Line int
}

// Span is a range of lines in one source file.
type Span struct {
	File  string
	Lines Range
	// Line is the manifest line where the span starts.
	Line int
}

// Exclusion leaves a range of source lines out of every page.
type Exclusion struct {
	File   string
	Lines  Range
	Reason string
	// Line is the manifest line where the exclusion starts.
	Line int
}

// Range is an inclusive range of 1-based line numbers.
type Range struct {
	Start int
	End   int
}

var rangeText = regexp.MustCompile(`^([1-9][0-9]*)(?:-([1-9][0-9]*))?$`)

// ParseRange reads s as "A-B" or "A", with 1 ≤ A ≤ B. "A" is the range
// A-A. It does not check B against a source's line count.
func ParseRange(s string) (Range, error) {
	m := rangeText.FindStringSubmatch(s)
	if m == nil {
		return Range{}, fmt.Errorf("%q is not A-B or A, with whole numbers from 1", s)
	}
	start, err := strconv.Atoi(m[1])
	if err != nil {
		return Range{}, fmt.Errorf("%q: %s is too large", s, m[1])
	}
	end := start
	if m[2] != "" {
		if end, err = strconv.Atoi(m[2]); err != nil {
			return Range{}, fmt.Errorf("%q: %s is too large", s, m[2])
		}
	}
	if end < start {
		return Range{}, fmt.Errorf("%q ends before it starts", s)
	}
	return Range{Start: start, End: end}, nil
}

// String gives the range as "A-B", or as "A" when it is one line.
func (r Range) String() string {
	if r.Start == r.End {
		return strconv.Itoa(r.Start)
	}
	return fmt.Sprintf("%d-%d", r.Start, r.End)
}

// Len is the number of lines in the range.
func (r Range) Len() int {
	return r.End - r.Start + 1
}
