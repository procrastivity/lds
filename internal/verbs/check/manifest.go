package check

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/templates"
)

const (
	codeIndexReadmeDrift = "index.readme-drift"
	codeIndexLabelStale  = "index.label-stale"
)

// checkReadmeManifest compares recorded README bytes with their rendered
// hash. A missing recorded README is advisory, even in an empty layer.
// In a README that matches its hash, an index label that differs from
// its page's current title is advisory too.
func checkReadmeManifest(r *Report, root *safefs.Root, cfg *project.Config) error {
	if _, err := root.Stat(project.ManifestFile); errors.Is(err, safefs.ErrSymlink) {
		r.Skip(Skipped{Path: project.ManifestFile, Code: skipScanSymlink, Reason: "symlink not followed"})
		return nil
	}
	m, _, err := scaffold.LoadManifest(root, "check")
	if err != nil {
		return err
	}
	missing := map[string]bool{}
	for _, f := range r.Findings {
		if f.Code == codeIndexReadmeMissing {
			missing[path.Join(f.Path, readmeName)] = true
		}
	}
	for _, e := range m.Files {
		if path.Base(e.Path) != readmeName {
			continue
		}
		data, err := root.ReadFile(e.Path, scaffold.MaxReadmeBytes)
		switch {
		case isNotExist(err):
			if missing[e.Path] {
				continue // the folder's index check already reported it
			}
			f := Finding{
				Code: codeIndexReadmeMissing, Severity: Advisory, Path: e.Path,
				Message: "recorded README is missing; its entry remains in " + project.ManifestFile,
			}
			if ok, err := missingTypeReadme(root, cfg, e.Path); err != nil {
				return err
			} else if ok {
				f.Message = "recorded README is missing and its type folder has no page; run lds check --fix to drop its entry in " + project.ManifestFile
				f.fixable = true
			}
			r.Add(f)
		case errors.Is(err, safefs.ErrSymlink), errors.Is(err, safefs.ErrNotRegular), errors.Is(err, safefs.ErrTooLarge):
			r.Skip(Skipped{Path: e.Path, Code: skipStructureUnread, Reason: "README drift not checked: " + scaffold.UnwrapPath(err).Error()})
		case err != nil:
			return err
		case project.HashPrefix+templates.Hash(data) != e.Rendered:
			r.Add(Finding{
				Code: codeIndexReadmeDrift, Severity: Advisory, Path: e.Path,
				Message: "README differs from its rendered hash in " + project.ManifestFile,
			})
		default:
			if err := checkLabels(r, root, cfg, e, data); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkLabels reports each index label of the recorded README e, with
// bytes data, that differs from the current title of its page.
func checkLabels(r *Report, root *safefs.Root, cfg *project.Config, e project.Entry, data []byte) error {
	stale, err := scaffold.StaleLabels(root, cfg, e)
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	for _, s := range stale {
		r.Add(Finding{
			Code: codeIndexLabelStale, Severity: Advisory, Path: e.Path,
			Line: slices.Index(lines, s.Line()) + 1,
			Message: fmt.Sprintf("index label %q of %s differs from the page title %q; run lds template update %s",
				s.Label, s.Dest, s.Title, e.Path),
		})
	}
	return nil
}
