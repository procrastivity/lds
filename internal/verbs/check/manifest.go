package check

import (
	"errors"
	"path"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/templates"
)

const codeIndexReadmeDrift = "index.readme-drift"

// checkReadmeManifest compares recorded README bytes with their rendered
// hash. A missing recorded README is advisory, even in an empty layer.
func checkReadmeManifest(r *Report, root *safefs.Root) error {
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
			r.Add(Finding{
				Code: codeIndexReadmeMissing, Severity: Advisory, Path: e.Path,
				Message: "recorded README is missing; its entry remains in " + project.ManifestFile,
			})
		case errors.Is(err, safefs.ErrSymlink), errors.Is(err, safefs.ErrNotRegular), errors.Is(err, safefs.ErrTooLarge):
			r.Skip(Skipped{Path: e.Path, Code: skipStructureUnread, Reason: "README drift not checked: " + scaffold.UnwrapPath(err).Error()})
		case err != nil:
			return err
		case project.HashPrefix+templates.Hash(data) != e.Rendered:
			r.Add(Finding{
				Code: codeIndexReadmeDrift, Severity: Advisory, Path: e.Path,
				Message: "README differs from its rendered hash in " + project.ManifestFile,
			})
		}
	}
	return nil
}
