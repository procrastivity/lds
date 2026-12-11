package cli_test

import (
	"strings"
	"testing"
)

// TestOther_PageInEngineeringOtherPassesCheck puts a page in
// engineering/other/ and checks that lds check reports no error (ADR-0007).
func TestOther_PageInEngineeringOtherPassesCheck(t *testing.T) {
	root := initRoot(t)
	env := initEnv(t)
	if r := runFrom(t, root, env, "init"); r.exitCode != 0 {
		t.Fatalf("init: %s", r.stderr)
	}
	initWrite(t, root, "engineering/other/release/HANDOFF.md", "# Handoff\n\n{{unfilled}}\n\nTODO: later.\n")
	initWrite(t, root, "docs/other/handoffs/2026-11.md", "# Handoff\n\nNotes.\n")
	c := runFrom(t, root, env, "check")
	if c.exitCode != 0 || strings.Contains(c.stdout, "layout.unknown-folder") || strings.Contains(c.stdout, "error") {
		t.Fatalf("check: exit=%d stdout=%q stderr=%q; want no error", c.exitCode, c.stdout, c.stderr)
	}
}

// TestOther_MarkdownInUserSubfolderWarns puts a Markdown file in a
// subfolder of docs/ and checks that lds check and lds init warn, and name
// lds survey.
func TestOther_MarkdownInUserSubfolderWarns(t *testing.T) {
	root := initRoot(t)
	env := initEnv(t)
	if r := runFrom(t, root, env, "init"); r.exitCode != 0 || r.stderr != "" {
		t.Fatalf("init: exit=%d stderr=%q", r.exitCode, r.stderr)
	}
	initWrite(t, root, "docs/handoffs/x.md", "# Handoff\n")

	c := runFrom(t, root, env, "check")
	if c.exitCode != 0 || !strings.Contains(c.stdout, "docs/handoffs") ||
		!strings.Contains(c.stdout, "advisory: layout.user-unsorted") || !strings.Contains(c.stdout, "lds survey") {
		t.Fatalf("check: exit=%d stdout=%q; want an advisory that names lds survey", c.exitCode, c.stdout)
	}

	i := runFrom(t, root, env, "init")
	if i.exitCode != 0 || !strings.Contains(i.stderr, "warning: folder docs/handoffs holds 1 Markdown file(s)") ||
		!strings.Contains(i.stderr, "lds survey") || i.stdout != "lds init: already current\n" {
		t.Fatalf("init: exit=%d stdout=%q stderr=%q; want a warning that names lds survey", i.exitCode, i.stdout, i.stderr)
	}
}
