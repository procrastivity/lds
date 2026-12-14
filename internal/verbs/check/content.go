package check

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/procrastivity/lds/internal/markdown"
	"github.com/procrastivity/lds/internal/project"
)

// Finding codes for page content.
const (
	codeContentPlaceholder   = "content.placeholder"
	codeContentGuidance      = "content.guidance"
	codeContentTODO          = "content.todo"
	codeContentSplitTable    = "content.split-table"
	codeSizeCodeBlock        = "size.code-block"
	codeSizeTable            = "size.table"
	codeSizeList             = "size.list"
	codeUserRefNoEngineering = "user-reference.no-engineering-link"
)

var (
	// placeholderPattern is a template placeholder left unfilled: {{name}},
	// with optional spaces inside the braces (plan item C).
	placeholderPattern = regexp.MustCompile(`\{\{\s*[A-Za-z_][A-Za-z0-9_.-]*\s*\}\}`)
	// guidancePattern is the start of a template guidance comment,
	// <!-- lds: … -->, which may run over several lines (plan item C).
	guidancePattern = regexp.MustCompile(`<!--\s*lds:`)
	// featureGuidancePattern is a template guidance comment line in a
	// .feature page: # lds: ….
	featureGuidancePattern = regexp.MustCompile(`^\s*#\s*lds:`)
	// todoPattern is a TODO: stub (brief, decision 11).
	todoPattern = regexp.MustCompile(`\bTODO:`)
)

// checkContent checks each scanned page's prose for unfilled template
// markers and TODO: stubs, each main page for blocks that may belong in an
// appendix, and each user reference page for its link into the
// engineering reference. A page in an other/ folder gets none of these.
// Code (fences, indented blocks and code spans) is never examined. A
// .feature page gets the marker rules only, on its raw lines.
func checkContent(r *Report, ps *pageSet, cfg *project.Config) error {
	for _, rel := range ps.scanned {
		p, err := ps.get(rel)
		if err != nil {
			return err
		}
		if p.parsed == nil {
			continue // the page scan recorded the skip
		}
		if cfg.InOther(rel) {
			continue // history: no layer or template rule applies
		}
		checkMarkers(r, rel, p.parsed)
		checkSplitTables(r, rel, p.parsed)
		if !inAppendix(rel) {
			checkSizes(r, rel, p.parsed, cfg.Thresholds)
		}
		checkUserReference(r, rel, p.parsed, cfg)
	}
	for _, rel := range ps.features {
		p, err := ps.get(rel)
		if err != nil {
			return err
		}
		for i, line := range p.lines {
			checkLine(r, rel, i+1, line, featureGuidancePattern, "# lds: …")
		}
	}
	return nil
}

// checkMarkers reports placeholders, guidance comments and TODO: stubs
// outside code, one finding per code and line.
func checkMarkers(r *Report, rel string, p *markdown.Page) {
	for i, line := range p.Prose {
		if !p.Code[i] {
			checkLine(r, rel, i+1, line, guidancePattern, "<!-- lds: … -->")
		}
	}
}

// checkSplitTables reports each table delimiter row that a blank line and
// more pipe rows follow. The rows lost their header row, so a Markdown
// reader shows them as text. The finding is advisory: the pattern is a
// sign, and the rows could be on purpose.
func checkSplitTables(r *Report, rel string, p *markdown.Page) {
	for _, line := range p.SplitTables() {
		r.Add(Finding{
			Code: codeContentSplitTable, Severity: Advisory, Path: rel, Line: line,
			Message: "table delimiter row is followed by a blank line and more pipe rows; the rows lost their header, so repeat the header row and delimiter row before them, or remove the blank line",
		})
	}
}

// checkLine reports the placeholders, the guidance comment and the TODO:
// stub on line n of rel. guidance matches the page's guidance comment,
// and comment is how the message shows it.
func checkLine(r *Report, rel string, n int, line string, guidance *regexp.Regexp, comment string) {
	if found := placeholderPattern.FindAllString(line, -1); len(found) > 0 {
		r.Add(Finding{
			Code: codeContentPlaceholder, Severity: Error, Path: rel, Line: n,
			Message: "unfilled template placeholder " + strings.Join(unique(found), ", "),
		})
	}
	if guidance.MatchString(line) {
		r.Add(Finding{
			Code: codeContentGuidance, Severity: Error, Path: rel, Line: n,
			Message: "template guidance comment " + comment + " is still in the page",
		})
	}
	if todoPattern.MatchString(line) {
		r.Add(Finding{
			Code: codeContentTODO, Severity: Advisory, Path: rel, Line: n,
			Message: "TODO: stub; fill it when the fact is known",
		})
	}
}

// checkSizes reports each code block, table and list at or above its
// threshold (brief, decision 7). These findings are advisory.
func checkSizes(r *Report, rel string, p *markdown.Page, th project.Thresholds) {
	advise := func(code string, line, n, limit int, what string) {
		if n < limit {
			return
		}
		r.Add(Finding{
			Code: code, Severity: Advisory, Path: rel, Line: line,
			Message: fmt.Sprintf("%s: %d %s (threshold %d); consider an appendix", what, n, unitOf(code), limit),
		})
	}
	for _, b := range p.CodeBlocks() {
		advise(codeSizeCodeBlock, b.Start, b.Lines, th.CodeBlockLines, "code block")
	}
	for _, t := range p.Tables() {
		advise(codeSizeTable, t.Start, t.Rows, th.TableRows, "table")
	}
	for _, l := range p.Lists() {
		advise(codeSizeList, l.Start, l.Items, th.ListItems, "list")
	}
}

func unitOf(code string) string {
	switch code {
	case codeSizeCodeBlock:
		return "lines"
	case codeSizeTable:
		return "rows"
	default:
		return "items"
	}
}

// checkUserReference reports a page in the user track's reference/ folder
// that has no link into the engineering reference layer, which stays the
// single source of truth (brief, decision 11). A README is an index, not a
// reference page.
func checkUserReference(r *Report, rel string, p *markdown.Page, cfg *project.Config) {
	if cfg.Tracks.User == "" || path.Base(rel) == readmeName {
		return
	}
	if !within(rel, path.Join(cfg.Tracks.User, "reference")) {
		return
	}
	layer, ok := cfg.Layer("reference")
	if !ok || layer.Skip {
		return
	}
	refDir := cfg.LayerDir(layer)
	for target := range linkedPaths(rel, p) {
		if within(target, refDir) {
			return
		}
	}
	r.Add(Finding{
		Code: codeUserRefNoEngineering, Severity: Advisory, Path: rel,
		Message: fmt.Sprintf("user reference page has no link into %s; end it with a **Full detail** link to the engineering reference", refDir),
	})
}

// inAppendix reports whether rel lies in an appendices/ folder.
func inAppendix(rel string) bool {
	for _, part := range strings.Split(path.Dir(rel), "/") {
		if part == appendicesName {
			return true
		}
	}
	return false
}

// unique returns ss without repeats, in first-seen order.
func unique(ss []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range ss {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
