package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/verbs/assetupdate"
	"github.com/procrastivity/lds/internal/verbs/templateupdate"
)

// TestTemplateUpdate_IgnoreFile checks that a template update that saves
// a bundle first adds the updates/ line to .lds/.gitignore, and that a
// dry run does not.
func TestTemplateUpdate_IgnoreFile(t *testing.T) {
	root, _, env := updateProject(t, "project")
	initWrite(t, root, project.IgnoreFile, "# mine\n")

	preview := runFrom(t, root, env, "template", "update", updateFirst, "--dry-run", "--json")
	if preview.exitCode != 0 || updateRead(t, root, project.IgnoreFile) != "# mine\n" {
		t.Fatalf("a dry run changed the ignore file: %+v", preview)
	}

	applied := runFrom(t, root, env, "template", "update", updateFirst, "--json")
	var p templateupdate.Result
	if err := json.Unmarshal([]byte(applied.stdout), &p); err != nil || applied.exitCode != 0 {
		t.Fatalf("apply: %+v, %v", applied, err)
	}
	if p.Ignore != scaffold.StatusUpdated || updateRead(t, root, project.IgnoreFile) != "# mine\nupdates/\n" {
		t.Fatalf("ignore = %q, file %q", p.Ignore, updateRead(t, root, project.IgnoreFile))
	}

	// A second update with the line in place reports no ignore change.
	initWrite(t, filepath.Join(root, ".lds/assets"), "templates/spec-feature.md", updateOld)
	again := runFrom(t, root, env, "template", "update", updateFirst, "--json")
	var q templateupdate.Result
	if err := json.Unmarshal([]byte(again.stdout), &q); err != nil || again.exitCode != 0 || q.Ignore != "" {
		t.Fatalf("second apply: %+v, %+v, %v", again, q, err)
	}
}

// TestAssetUpdate_IgnoreFile checks that a project-scope asset update
// creates .lds/.gitignore before it saves a bundle, and that a
// user-scope update writes no ignore file.
func TestAssetUpdate_IgnoreFile(t *testing.T) {
	cwd, root, share, _, _, env := rawFixture(t, "project")
	initWrite(t, share, rawAsset, "New template\n")
	r := runFrom(t, cwd, env, "asset", "update", rawAsset, "--json")
	var p assetupdate.Result
	if err := json.Unmarshal([]byte(r.stdout), &p); err != nil || r.exitCode != 0 {
		t.Fatalf("project update: %+v, %v", r, err)
	}
	if p.Ignore != scaffold.StatusCreated || updateRead(t, root, project.IgnoreFile) != scaffold.IgnoreContent {
		t.Fatalf("ignore = %q", p.Ignore)
	}

	cwd, root, share, _, _, env = rawFixture(t, "user")
	initWrite(t, share, rawAsset, "New template\n")
	r = runFrom(t, cwd, env, "asset", "update", rawAsset, "--scope", "user", "--json")
	var u assetupdate.Result
	if err := json.Unmarshal([]byte(r.stdout), &u); err != nil || r.exitCode != 0 || u.Ignore != "" {
		t.Fatalf("user update: %+v, %+v, %v", r, u, err)
	}
	for _, dir := range []string{root, cwd} {
		if _, err := os.Stat(filepath.Join(dir, ".gitignore")); !os.IsNotExist(err) {
			t.Fatalf("user scope wrote an ignore file in %s: %v", dir, err)
		}
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(project.IgnoreFile))); !os.IsNotExist(err) {
			t.Fatalf("user scope wrote %s in %s: %v", project.IgnoreFile, dir, err)
		}
	}
}
