// Package assetupdate updates explicitly named, recorded raw exports.
package assetupdate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/procrastivity/lds/internal/asset"
	"github.com/procrastivity/lds/internal/cliflags"
	"github.com/procrastivity/lds/internal/iostreams"
	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/surface"
	"github.com/procrastivity/lds/internal/templates"
	"github.com/procrastivity/lds/internal/textdiff"
)

// Command constructs the asset update leaf.
func Command(streams *iostreams.Streams) *cobra.Command {
	var opts Options
	cmd := &cobra.Command{
		Use: "update <asset>...", Short: "update recorded raw exports from shipped defaults",
		Long: `Update explicitly named raw templates and guides from shipped defaults,
bypassing project and user overrides. Names match asset export, not file paths.
Only existing manifest-recorded exports are eligible. Existing rendered pages
and unrecorded overrides do not change.

Project scope is the default. User scope works outside a project and keeps
its manifest, bases and recovery under the user LDS root. --project-root
cannot combine with user scope.

Preflight checks every target before any writes. Edited exports show a diff
and refuse without --force. Force never bypasses missing or corrupt bases.
--dry-run uses the same checks without writing anything. Before application,
save exact raw base, ours, theirs and entries in scope-local recovery bundles.
In project scope, bundles are local: first add the line "updates/" to
.lds/.gitignore, or create that file, and keep its other lines. No merge, restore or cleanup is performed. A failed application can be partial;
inspect the reported file and entry states before retrying.`,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.MinimumNArgs(1)(cmd, args); err != nil {
				return err
			}
			if opts.Scope != "project" && opts.Scope != "user" {
				return fmt.Errorf("--scope must be project or user")
			}
			if opts.Scope == "user" && cmd.Flags().Changed("project-root") {
				return fmt.Errorf("--project-root cannot combine with user scope")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cliflags.FromContext(cmd.Context())
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			r, err := Run(cwd, flags.ProjectRoot, args, opts)
			if err != nil {
				return err
			}
			if flags.JSON {
				return json.NewEncoder(streams.Out).Encode(r)
			}
			_, err = fmt.Fprint(streams.Out, r.text())
			return err
		},
	}
	cmd.Flags().StringVar(&opts.Scope, "scope", "project", "export scope: project or user")
	cmd.Flags().BoolVar(&opts.DryRun, "dry-run", false, "preview without any writes")
	cmd.Flags().BoolVar(&opts.Force, "force", false, "replace edited exports after retaining recovery")
	surface.Annotate(cmd, surface.Plumbing)
	return cmd
}

// Options selects the owning scope, preview and edited-file replacement.
type Options struct {
	Scope         string
	DryRun, Force bool
}

// Provenance identifies the raw bytes and their shipped source.
type Provenance struct {
	Source   string `json:"source"`
	Template string `json:"template"`
}

// Target reports one raw export. Failure reports also classify file and entry
// state independently and identify targets application did not attempt.
type Target struct {
	Asset      string     `json:"asset"`
	Path       string     `json:"path"`
	Status     string     `json:"status"`
	Modified   bool       `json:"modified"`
	Before     Provenance `json:"before"`
	After      Provenance `json:"after"`
	Diff       string     `json:"diff"`
	Recovery   string     `json:"recovery,omitempty"`
	Reason     string     `json:"reason,omitempty"`
	FileState  string     `json:"fileState,omitempty"`
	EntryState string     `json:"entryState,omitempty"`
}

// Result describes one scope's update batch.
type Result struct {
	SchemaVersion int    `json:"schemaVersion"`
	Scope         string `json:"scope"`
	Root          string `json:"root"`
	DryRun        bool   `json:"dryRun"`
	// Ignore is "created" or "updated" when a project-scope run wrote
	// .lds/.gitignore before it saved a recovery bundle.
	Ignore  string   `json:"ignore,omitempty"`
	Targets []Target `json:"targets"`
}

func (r *Result) text() string {
	var b strings.Builder
	if r.Ignore != "" {
		fmt.Fprintf(&b, "%s %s\n", r.Ignore, project.IgnoreFile)
	}
	for _, t := range r.Targets {
		fmt.Fprintf(&b, "%s (%s): %s\nbefore: %s %s\nafter: %s %s\n", t.Asset, t.Path, t.Status,
			t.Before.Source, t.Before.Template, t.After.Source, t.After.Template)
		if t.Reason != "" {
			fmt.Fprintf(&b, "reason: %s\n", t.Reason)
		}
		if t.Recovery != "" {
			fmt.Fprintf(&b, "recovery: %s\n", t.Recovery)
		}
		if t.FileState != "" {
			fmt.Fprintf(&b, "file: %s; entry: %s\n", t.FileState, t.EntryState)
		}
		b.WriteString(t.Diff)
	}
	return b.String()
}

type change struct {
	before, after      project.Entry
	base, ours, theirs []byte
	mode               fs.FileMode
}

type store struct {
	root                     *safefs.Root
	manifest, bases, updates string
}

// Run preflights all names, retains complete recovery, then replaces each
// changed export and its entry. It does not promise a batch transaction.
func Run(cwd, override string, names []string, opts Options) (*Result, error) {
	s, err := openStore(cwd, override, opts.Scope)
	if err != nil {
		return nil, err
	}
	manifestBytes, err := readFile(s.root, s.manifest)
	if err != nil {
		return nil, ldserr.New("refusal.asset-update", err.Error())
	}
	m, err := project.ParseManifest(s.manifest, manifestBytes)
	if err != nil {
		return nil, ldserr.New("refusal.asset-update", err.Error())
	}
	entries := map[string]project.Entry{}
	for _, e := range m.Files {
		entries[e.Path] = e
	}
	r := &Result{SchemaVersion: 1, Scope: opts.Scope, Root: s.root.Path(), DryRun: opts.DryRun, Targets: []Target{}}
	var changes []change
	seen := map[string]bool{}
	code := ""
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		rel := name
		if opts.Scope == "project" {
			rel = ".lds/assets/" + name
		}
		t := Target{Asset: name, Path: rel, Status: "refused"}
		c, err := s.plan(entries, name, rel)
		t.Before = Provenance{Source: c.before.Source, Template: c.before.Template}
		t.After = Provenance{Source: c.after.Source, Template: c.after.Template}
		if err == nil {
			t.Modified = !bytes.Equal(c.ours, c.base)
			t.Diff = textdiff.Unified(rel, c.ours, c.theirs)
			if t.Modified && !opts.Force {
				err = fmt.Errorf("modified; use --force to replace edits after saving recovery")
			}
		}
		if err != nil {
			t.Reason = err.Error()
			// Eligibility refusals take precedence over missing shipped assets.
			var missing *ldserr.Error
			if errors.As(err, &missing) && missing.Code == "not-found.asset" {
				if code == "" {
					code = "not-found.asset"
				}
			} else {
				code = "refusal.asset-update"
			}
		} else if project.EqualEntry(c.before, c.after) && bytes.Equal(c.ours, c.theirs) {
			t.Status = "current"
		} else {
			t.Status = "would-update"
		}
		r.Targets = append(r.Targets, t)
		changes = append(changes, c)
	}
	if code != "" {
		return nil, ldserr.New(code, "batch refused; nothing changed\n"+r.text())
	}
	// A project-scope run that saves a bundle keeps .lds/updates/ out of
	// git first. The user scope is not in a project.
	var ignore scaffold.IgnorePlan
	if opts.Scope == "project" && slices.ContainsFunc(r.Targets, func(t Target) bool { return t.Status != "current" }) {
		if ignore, err = scaffold.PlanIgnore(s.root, "asset update"); err != nil {
			return nil, err
		}
	}
	if opts.DryRun {
		return r, nil
	}
	if err := s.checkManifest(manifestBytes); err != nil {
		return nil, ldserr.New("refusal.update-conflict", err.Error())
	}
	for _, c := range changes {
		if err := s.checkFile(c); err != nil {
			return nil, ldserr.New("refusal.update-conflict", err.Error())
		}
	}
	if err := ignore.Apply(s.root, "asset update"); err != nil {
		return nil, ldserr.New("internal.update-recovery", "no exports or entries changed; "+err.Error()+"\n"+r.text())
	}
	if ignore.Status != scaffold.StatusCurrent {
		r.Ignore = ignore.Status
	}
	if err := s.retain(r, changes); err != nil {
		return nil, ldserr.New("internal.update-recovery", "no exports or entries changed; "+err.Error()+"\n"+r.text())
	}
	for i, c := range changes {
		if r.Targets[i].Status == "current" {
			continue
		}
		if err := s.checkManifest(manifestBytes); err != nil {
			return nil, s.applicationError(r, changes, err)
		}
		if err := s.checkFile(c); err != nil {
			return nil, s.applicationError(r, changes, err)
		}
		r.Targets[i].Status = "attempted"
		if !bytes.Equal(c.ours, c.theirs) {
			if err := s.root.ReplaceAtomicKeepMode(c.before.Path, c.theirs); err != nil {
				return nil, s.applicationError(r, changes, err)
			}
		}
		if m.Merge([]project.Entry{c.after}) {
			encoded, err := m.Encode()
			if err != nil {
				return nil, s.applicationError(r, changes, err)
			}
			if err := s.checkManifest(manifestBytes); err != nil {
				return nil, s.applicationError(r, changes, err)
			}
			if err := s.root.ReplaceAtomic(s.manifest, encoded); err != nil {
				return nil, s.applicationError(r, changes, err)
			}
			manifestBytes = encoded
		}
		r.Targets[i].Status = "updated"
	}
	return r, nil
}

func openStore(cwd, override, scope string) (store, error) {
	var s store
	var dir string
	var err error
	switch scope {
	case "project":
		dir, err = project.FindRoot(cwd, override)
		s.manifest, s.bases, s.updates = project.ManifestFile, project.BasesDir, ".lds/updates"
	case "user":
		if override != "" {
			return s, fmt.Errorf("--project-root cannot combine with user scope")
		}
		dir, err = asset.OverrideDir()
		if err == nil {
			dir, err = filepath.Abs(dir)
		}
		s.manifest, s.bases, s.updates = "manifest.yaml", "bases", "updates"
	default:
		return s, fmt.Errorf("scope must be project or user")
	}
	if err == nil {
		s.root, err = safefs.New(dir)
	}
	return s, err
}

func (s store) plan(entries map[string]project.Entry, name, rel string) (change, error) {
	var c change
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\x00") ||
		(!strings.HasPrefix(name, "templates/") && !strings.HasPrefix(name, "guide/")) {
		return c, fmt.Errorf("require a safe templates/ or guide/ asset name")
	}
	e, ok := entries[rel]
	if !ok || e.Asset != name || (e.Source != "default" && e.Source != "embedded") || len(e.Vars) != 0 || e.Template != e.Rendered {
		return c, fmt.Errorf("not a manifest-recorded raw export in this scope")
	}
	c.before = e
	info, err := s.root.Stat(rel)
	if err != nil {
		return c, err
	}
	c.mode = info.Mode().Perm()
	c.ours, err = readFile(s.root, rel)
	if err != nil {
		return c, err
	}
	sha := strings.TrimPrefix(e.Template, project.HashPrefix)
	c.base, ok, err = templates.LoadBase(s.root, s.bases, sha)
	if err != nil {
		return c, fmt.Errorf("cannot recover base: %w", err)
	}
	if !ok {
		projectRoot := s.root.Path()
		if s.manifest == "manifest.yaml" {
			projectRoot = ""
		}
		live, liveErr := asset.ResolveIn(projectRoot, name)
		if liveErr == nil && templates.Hash(live.Bytes()) == sha {
			c.base, ok = live.Bytes(), true
		}
	}
	if !ok {
		return c, fmt.Errorf("original raw base is missing")
	}
	// Predictable unsafe state paths refuse during preflight, not retention.
	for _, dir := range []string{s.bases, s.updates} {
		if err := checkDirectory(s.root, dir); err != nil {
			return c, err
		}
	}
	shipped, err := asset.Shipped(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return c, ldserr.New("not-found.asset", err.Error())
		}
		return c, err
	}
	c.theirs = shipped.Bytes()
	c.after = e
	c.after.Source = shipped.Source.String()
	c.after.Template = project.HashPrefix + templates.Hash(c.theirs)
	c.after.Rendered = c.after.Template
	if _, _, err := templates.LoadBase(s.root, s.bases, templates.Hash(c.theirs)); err != nil {
		return c, fmt.Errorf("cannot retain proposed base: %w", err)
	}
	return c, nil
}

func readFile(root *safefs.Root, rel string) ([]byte, error) {
	info, err := root.Stat(rel)
	if err != nil {
		return nil, err
	}
	return root.ReadFile(rel, info.Size())
}

func checkDirectory(root *safefs.Root, rel string) error {
	info, err := root.Stat(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", rel)
	}
	return nil
}

func (s store) checkManifest(want []byte) error {
	got, err := readFile(s.root, s.manifest)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return fmt.Errorf("%s changed since preflight", s.manifest)
	}
	return nil
}

func (s store) checkFile(c change) error {
	got, err := readFile(s.root, c.before.Path)
	if err != nil {
		return err
	}
	info, err := s.root.Stat(c.before.Path)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, c.ours) || info.Mode().Perm() != c.mode {
		return fmt.Errorf("%s changed since preflight", c.before.Path)
	}
	return nil
}

func (s store) applicationError(r *Result, changes []change, cause error) error {
	entries := map[string]project.Entry{}
	data, err := readFile(s.root, s.manifest)
	if err == nil {
		m, parseErr := project.ParseManifest(s.manifest, data)
		if parseErr == nil {
			for _, e := range m.Files {
				entries[e.Path] = e
			}
		}
	}
	for i, c := range changes {
		t := &r.Targets[i]
		if t.Status == "would-update" {
			t.Status = "unattempted"
		}
		got, err := readFile(s.root, c.before.Path)
		t.FileState = "unknown"
		if err == nil {
			t.FileState = classify(bytes.Equal(got, c.ours), bytes.Equal(got, c.theirs))
		}
		e, ok := entries[c.before.Path]
		t.EntryState = "unknown"
		if ok {
			t.EntryState = classify(project.EqualEntry(e, c.before), project.EqualEntry(e, c.after))
		}
	}
	return ldserr.New("internal.update-incomplete", cause.Error()+"; stopped; do not retry blindly\n"+r.text())
}

func classify(before, after bool) string {
	switch {
	case before && after:
		return "both"
	case before:
		return "original"
	case after:
		return "proposed"
	default:
		return "unknown"
	}
}
