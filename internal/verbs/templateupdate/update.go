// Package templateupdate applies explicit template changes to named pages.
package templateupdate

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/procrastivity/lds/internal/cliflags"
	"github.com/procrastivity/lds/internal/iostreams"
	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/surface"
	"github.com/procrastivity/lds/internal/templates"
	"github.com/procrastivity/lds/internal/textdiff"
	assetverb "github.com/procrastivity/lds/internal/verbs/asset"
)

// Command constructs the template family and its update leaf.
func Command(streams *iostreams.Streams) *cobra.Command {
	parent := &cobra.Command{Use: "template", Short: "manage explicit template changes"}
	var opts Options
	var destinations []string
	cmd := &cobra.Command{
		Use: "update <page>...", Short: "update named rendered pages with recoverable replacements",
		Long: `Apply the current version of each page's recorded template, using its
recorded variables. Paths are relative to the current directory, or absolute
within the project. Only manifest-recorded rendered pages are accepted.

--template names one destination asset, such as templates/spec-rfc.md,
for every named page. Cross-kind destinations are allowed without moving
or renaming pages. Resolution uses project, user, share, then embedded
copies of a shipped asset. Configuration never selects a destination.
--migration reads version-1 YAML with per-page rename, remove and set
operations. Its page keys are project-root-relative. Unspecified variables
keep their values; missing and unused variables still refuse. No values
come from the clock or environment. Neighboring files do not change.

All targets must pass preflight before any writes. Modified pages show a
diff and refuse without --force. Force replaces edits, without merging.
Missing or corrupt bases refuse even with --force. Before replacement,
save base, ours, theirs and manifest entries under .lds/updates/<id>/.
Bundles are local: first add the line "updates/" to .lds/.gitignore, or
create that file, and keep its other lines. No clean Git worktree is required. Recovery bundles are never collected.

--dry-run shows proposed diffs and outcomes without writing anything.
It can be combined with --force. No command prompts for confirmation.
An I/O failure after application starts can leave partial results; the
error reports actual page state and recovery locations.`,
		Example: "  lds template update engineering/specs/example.md --dry-run\n  lds template update engineering/specs/example.md --force",
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.MinimumNArgs(1)(cmd, args); err != nil {
				return err
			}
			for _, dest := range destinations {
				if dest == "" || (opts.Template != "" && opts.Template != dest) {
					return fmt.Errorf("--template requires one nonempty destination per invocation")
				}
				opts.Template = dest
			}
			if cmd.Flags().Changed("migration") && opts.MigrationFile == "" {
				return fmt.Errorf("--migration requires a filename")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cliflags.FromContext(cmd.Context())
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			result, err := Run(cwd, flags.ProjectRoot, args, opts)
			if err != nil {
				return err
			}
			if flags.JSON {
				return json.NewEncoder(streams.Out).Encode(result)
			}
			_, err = fmt.Fprint(streams.Out, result.text())
			return err
		},
	}
	cmd.Flags().BoolVar(&opts.DryRun, "dry-run", false, "show proposed changes without any writes")
	cmd.Flags().BoolVar(&opts.Force, "force", false, "replace modified pages after saving recovery bundles")
	cmd.Flags().StringArrayVar(&destinations, "template", nil, "switch every named page to this templates/<asset> identity")
	cmd.Flags().StringVar(&opts.MigrationFile, "migration", "", "read per-page variable operations from a version-1 YAML file")
	surface.Annotate(cmd, surface.Plumbing)
	parent.AddCommand(cmd)
	return parent
}

// Options selects preview, replacement, a destination and variable migration.
type Options struct {
	DryRun, Force bool
	Template      string
	MigrationFile string
}

// Page reports one target's outcome and current-to-proposed diff.
type Page struct {
	Path      string         `json:"path"`
	Status    string         `json:"status"`
	Reason    string         `json:"reason,omitempty"`
	Diff      string         `json:"diff,omitempty"`
	Recovery  string         `json:"recovery,omitempty"`
	Manifest  string         `json:"manifest,omitempty"`
	Before    *project.Entry `json:"before,omitempty"`
	After     *project.Entry `json:"after,omitempty"`
	Migration *Operations    `json:"migration,omitempty"`
}

// Result describes the whole batch. Refusals include the report in the
// standard error envelope's message, with no partial success on stdout.
type Result struct {
	SchemaVersion int    `json:"schemaVersion"`
	Root          string `json:"root"`
	DryRun        bool   `json:"dryRun"`
	Manifest      string `json:"manifest"`
	// Ignore is "created" or "updated" when the run wrote
	// .lds/.gitignore before it saved a recovery bundle.
	Ignore string `json:"ignore,omitempty"`
	Pages  []Page `json:"pages"`
}

func (r *Result) text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "manifest: %s\n", r.Manifest)
	if r.Ignore != "" {
		fmt.Fprintf(&b, "%s %s\n", r.Ignore, project.IgnoreFile)
	}
	for _, p := range r.Pages {
		fmt.Fprintf(&b, "%s: %s", p.Path, p.Status)
		if p.Reason != "" {
			fmt.Fprintf(&b, " (%s)", p.Reason)
		}
		b.WriteByte('\n')
		for _, state := range []struct {
			name  string
			entry *project.Entry
		}{{"before", p.Before}, {"after", p.After}} {
			if state.entry != nil {
				data, _ := json.Marshal(state.entry)
				fmt.Fprintf(&b, "%s: %s\n", state.name, data)
			}
		}
		if p.Migration != nil {
			data, _ := json.Marshal(p.Migration)
			fmt.Fprintf(&b, "migration: %s\n", data)
		}
		if p.Recovery != "" {
			fmt.Fprintf(&b, "recovery: %s\n", p.Recovery)
		}
		if p.Manifest != "" {
			fmt.Fprintf(&b, "manifest entry: %s\n", p.Manifest)
		}
		b.WriteString(p.Diff)
	}
	return b.String()
}

type change struct {
	before, after            project.Entry
	base, ours, theirs       []byte
	oldTemplate, newTemplate []byte
}

// Run checks a batch without writes, then retains recovery data and applies
// it. Each page replacement is atomic, but the batch is not a transaction.
func Run(cwd, override string, names []string, opts Options) (*Result, error) {
	dir, err := project.FindRoot(cwd, override)
	if err != nil {
		return nil, err
	}
	root, err := safefs.New(dir)
	if err != nil {
		return nil, err
	}
	manifestBytes, err := root.ReadFile(project.ManifestFile, scaffold.MaxStateBytes)
	if err != nil {
		return nil, ldserr.New(project.CodeManifestInvalid, err.Error())
	}
	m, err := project.ParseManifest(project.ManifestFile, manifestBytes)
	if err != nil {
		return nil, err
	}
	entries := make(map[string]project.Entry, len(m.Files))
	for _, e := range m.Files {
		entries[e.Path] = e
	}
	migration, err := loadMigration(cwd, opts.MigrationFile)
	if err != nil {
		return nil, ldserr.New("validation.template-migration", err.Error())
	}
	r := &Result{SchemaVersion: 1, Root: dir, DryRun: opts.DryRun, Manifest: "unchanged", Pages: []Page{}}
	changes := make([]change, 0, len(names))
	seen := map[string]bool{}
	refused := false
	for _, name := range names {
		rel, err := targetPath(cwd, dir, name)
		if err == nil && seen[rel] {
			continue
		}
		seen[rel] = true
		p := Page{Path: rel, Status: "refused"}
		var c change
		ops, hasOps := migration[rel]
		if hasOps {
			p.Migration = &ops
		}
		if err == nil {
			c, err = planPage(root, entries, rel, opts, ops)
		}
		if opts.Template != "" || opts.MigrationFile != "" {
			if c.before.Path != "" {
				p.Before = &c.before
			}
			if c.after.Path != "" {
				p.After = &c.after
			}
		}
		if err != nil {
			p.Reason = err.Error()
			refused = true
		} else {
			p.Status = "would-update"
			if project.EqualEntry(c.before, c.after) && bytes.Equal(c.ours, c.theirs) {
				p.Status = "current"
			}
		}
		if c.after.Rendered != "" {
			p.Diff = textdiff.Unified(rel, c.ours, c.theirs)
		}
		r.Pages = append(r.Pages, p)
		changes = append(changes, c)
	}
	for _, rel := range sortedKeys(migration) {
		if !seen[rel] {
			r.Pages = append(r.Pages, Page{Path: rel, Status: "refused", Reason: "migration entry is not an explicitly named target"})
			refused = true
		}
	}
	if refused {
		return nil, ldserr.New("refusal.template-update", "batch refused; nothing changed\n"+r.text())
	}
	// A run that saves a bundle keeps .lds/updates/ out of git first.
	var ignore scaffold.IgnorePlan
	if slices.ContainsFunc(r.Pages, func(p Page) bool { return p.Status != "current" }) {
		if ignore, err = scaffold.PlanIgnore(root, "template update"); err != nil {
			return nil, err
		}
	}
	if opts.DryRun {
		return r, nil
	}
	if err := unchanged(root, project.ManifestFile, manifestBytes); err != nil {
		return nil, ldserr.New("refusal.update-conflict", err.Error())
	}
	for i, c := range changes {
		if err := unchanged(root, r.Pages[i].Path, c.ours); err != nil {
			return nil, ldserr.New("refusal.update-conflict", err.Error())
		}
	}
	if err := ignore.Apply(root, "template update"); err != nil {
		return nil, ldserr.New("internal.update-recovery", "no pages or manifest entries changed; "+err.Error()+"\n"+r.text())
	}
	if ignore.Status != scaffold.StatusCurrent {
		r.Ignore = ignore.Status
	}
	if err := retain(root, r, changes); err != nil {
		return nil, ldserr.New("internal.update-recovery", "no pages or manifest entries changed; "+err.Error()+"\n"+r.text())
	}
	for i, c := range changes {
		if r.Pages[i].Status == "current" {
			continue
		}
		if err := unchanged(root, project.ManifestFile, manifestBytes); err != nil {
			return nil, applicationError(root, r, changes, err)
		}
		if err := unchanged(root, c.before.Path, c.ours); err != nil {
			return nil, applicationError(root, r, changes, err)
		}
		if err := root.ReplaceAtomicKeepMode(c.before.Path, c.theirs); err != nil {
			return nil, applicationError(root, r, changes, err)
		}
		r.Pages[i].Status = "updated"
		m.Merge([]project.Entry{c.after})
		encoded, err := m.Encode()
		if err != nil {
			return nil, applicationError(root, r, changes, err)
		}
		// Check again after replacing the page, before replacing state.
		if err := unchanged(root, project.ManifestFile, manifestBytes); err != nil {
			return nil, applicationError(root, r, changes, err)
		}
		if err := root.ReplaceAtomic(project.ManifestFile, encoded); err != nil {
			return nil, applicationError(root, r, changes, err)
		}
		manifestBytes = encoded
		r.Manifest = "updated"
	}
	return r, nil
}

func targetPath(cwd, root, name string) (string, error) {
	full := name
	if !filepath.IsAbs(full) {
		full = filepath.Join(cwd, full)
	}
	rel, err := filepath.Rel(root, full)
	if err != nil {
		return name, err
	}
	rel = filepath.ToSlash(rel)
	if err := project.CheckPath("page", rel); err != nil {
		return name, err
	}
	return rel, nil
}

func planPage(root *safefs.Root, entries map[string]project.Entry, rel string, opts Options, ops Operations) (change, error) {
	var c change
	e, ok := entries[rel]
	if !ok || !strings.HasPrefix(e.Asset, "templates/") {
		return c, fmt.Errorf("not a manifest-recorded rendered page")
	}
	c.before = e
	info, err := root.Stat(rel)
	if err != nil {
		return c, err
	}
	c.ours, err = root.ReadFile(rel, info.Size())
	if err != nil {
		return c, err
	}
	sha := strings.TrimPrefix(e.Template, project.HashPrefix)
	c.oldTemplate, ok, err = templates.LoadBase(root, project.BasesDir, sha)
	if err != nil {
		return c, fmt.Errorf("cannot recover base: %w", err)
	}
	if !ok {
		// Legacy recovery uses the original identity, not the destination.
		// A retained base needs no live original asset.
		live, err := assetverb.Resolve(root.Path(), e.Asset)
		if err == nil && templates.Hash(live.Bytes()) == sha {
			c.oldTemplate, ok = live.Bytes(), true
		}
	}
	if !ok {
		return c, fmt.Errorf("original template base is missing")
	}
	c.base, err = templates.Render(c.oldTemplate, e.Vars)
	if err != nil {
		return c, err
	}
	if project.HashPrefix+templates.Hash(c.base) != e.Rendered {
		return c, fmt.Errorf("recovered base does not match the recorded rendered hash")
	}
	destination := e.Asset
	if opts.Template != "" {
		destination = opts.Template
	}
	if !strings.HasPrefix(destination, "templates/") {
		return c, fmt.Errorf("destination must be an asset identity below templates/")
	}
	resolved, err := assetverb.Resolve(root.Path(), destination)
	if err != nil {
		return c, err
	}
	c.newTemplate = resolved.Bytes()
	c.after = e
	c.after.Asset = destination
	c.after.Source = resolved.Source.String()
	c.after.Template = project.HashPrefix + templates.Hash(c.newTemplate)
	c.after.Rendered = ""
	c.after.Vars, err = ops.apply(e.Vars)
	if err == nil && opts.Template == "" && opts.MigrationFile == "" {
		// Plain updates refresh computed README indexes. Explicit switching
		// and migration keep recorded values unless an operation changes them.
		c.after.Vars, err = indexVars(root, c.newTemplate, e)
	}
	if err != nil {
		return c, err
	}
	c.theirs, err = templates.Render(c.newTemplate, c.after.Vars)
	if err != nil {
		return c, err
	}
	c.after.Rendered = project.HashPrefix + templates.Hash(c.theirs)
	// A corrupt existing destination for the new raw base is a predictable
	// refusal, not a retention failure to discover after writing bundles.
	if _, _, err := templates.LoadBase(root, project.BasesDir, templates.Hash(c.newTemplate)); err != nil {
		return c, fmt.Errorf("cannot retain proposed template base: %w", err)
	}
	if project.HashPrefix+templates.Hash(c.ours) != e.Rendered && !opts.Force {
		return c, fmt.Errorf("modified; use --force to replace edits after saving recovery data")
	}
	return c, nil
}

// indexVars returns the recorded variables of e, with each README index
// variable of the new template computed from the folders.
func indexVars(root *safefs.Root, newTemplate []byte, e project.Entry) (map[string]string, error) {
	names, err := templates.Placeholders(newTemplate)
	if err != nil {
		return nil, err
	}
	vars := maps.Clone(e.Vars)
	if vars == nil {
		vars = map[string]string{}
	}
	cfg, err := project.LoadConfig(root.Path())
	if err != nil {
		return vars, nil // no config: keep the recorded variables
	}
	computed, err := scaffold.IndexVars(root, cfg, e.Path, names)
	if err != nil {
		return nil, err
	}
	maps.Copy(vars, computed)
	return vars, nil
}

func unchanged(root *safefs.Root, rel string, want []byte) error {
	info, err := root.Stat(rel)
	if err != nil {
		return err
	}
	got, err := root.ReadFile(rel, info.Size())
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return fmt.Errorf("%s changed since preflight", rel)
	}
	return nil
}

func retain(root *safefs.Root, r *Result, changes []change) error {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return err
	}
	bundle := path.Join(".lds/updates", hex.EncodeToString(id[:]))
	for i, c := range changes {
		if r.Pages[i].Status == "current" {
			continue
		}
		for _, raw := range [][]byte{c.oldTemplate, c.newTemplate} {
			if err := templates.SaveBase(root, project.BasesDir, raw); err != nil {
				return err
			}
			if _, embedded := templates.ByHash(templates.Hash(raw)); !embedded {
				if err := root.SyncDir(project.BasesDir); err != nil {
					return err
				}
			}
		}
		dir := path.Join(bundle, fmt.Sprint(i+1))
		r.Pages[i].Recovery = dir
		if err := root.MkdirAll(dir); err != nil {
			return err
		}
		before, err := (&project.Manifest{Version: project.ManifestVersion, Files: []project.Entry{c.before}}).Encode()
		if err != nil {
			return err
		}
		after, err := (&project.Manifest{Version: project.ManifestVersion, Files: []project.Entry{c.after}}).Encode()
		if err != nil {
			return err
		}
		for _, file := range []struct {
			name string
			data []byte
		}{
			{"base.md", c.base},
			{"ours.md", c.ours},
			{"theirs.md", c.theirs},
			{"before.yaml", before},
			{"after.yaml", after},
		} {
			if err := root.CreateExclusive(path.Join(dir, file.name), file.data); err != nil {
				return err
			}
		}
		// File sync alone does not persist newly created directory entries.
		for _, rel := range []string{dir, bundle, ".lds/updates", ".lds"} {
			if err := root.SyncDir(rel); err != nil {
				return err
			}
		}
	}
	return nil
}

// A rename can succeed before its directory sync fails. Read back actual
// state rather than claiming a failed operation had no external effect.
func applicationError(root *safefs.Root, r *Result, changes []change, cause error) error {
	r.Manifest = "read back; see per-page entries"
	entries := map[string]project.Entry{}
	data, err := root.ReadFile(project.ManifestFile, scaffold.MaxStateBytes)
	if err == nil {
		var m *project.Manifest
		m, err = project.ParseManifest(project.ManifestFile, data)
		if err == nil {
			for _, e := range m.Files {
				entries[e.Path] = e
			}
		}
	}
	if err != nil {
		r.Manifest = "cannot read back: " + err.Error()
	}
	for i, c := range changes {
		if r.Pages[i].Status == "current" {
			continue
		}
		e := entries[c.before.Path]
		switch {
		case project.EqualEntry(e, c.after):
			r.Pages[i].Manifest = "matches-proposed"
		case project.EqualEntry(e, c.before):
			r.Pages[i].Manifest = "matches-original"
		default:
			r.Pages[i].Manifest = "unknown; inspect before recovery"
		}
		switch {
		case unchanged(root, c.before.Path, c.theirs) == nil:
			r.Pages[i].Status = "matches-proposed"
		case unchanged(root, c.before.Path, c.ours) == nil:
			r.Pages[i].Status = "matches-original"
		default:
			r.Pages[i].Status = "unknown; inspect before recovery"
		}
	}
	return ldserr.New("internal.update-incomplete", cause.Error()+"; stopped; do not retry blindly\n"+r.text())
}
