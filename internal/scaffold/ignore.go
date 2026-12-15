package scaffold

import (
	"bytes"
	"fmt"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
)

// IgnoreContent is the .lds/.gitignore that a verb creates when the file
// does not exist.
const IgnoreContent = "# Recovery bundles of lds template and asset updates. Git history holds\n" +
	"# both sides once the update is committed.\n" +
	project.IgnoreLine + "\n"

// IgnorePlan is the planned change to project.IgnoreFile.
type IgnorePlan struct {
	// Status is StatusCreated when the file does not exist,
	// StatusUpdated when it exists without the line, else StatusCurrent.
	Status string
	// Data is the new content when Status is not StatusCurrent.
	Data []byte
}

// PlanIgnore reads project.IgnoreFile and plans the change that puts
// project.IgnoreLine in it. A line matches when it ignores the updates
// folder of .lds: "updates", "updates/", "/updates" or "/updates/". When
// no line matches, the plan appends the line and keeps the other lines.
// A symlink or a non-regular file at the path is a CodeUnsafePath
// refusal.
func PlanIgnore(root *safefs.Root, verb string) (IgnorePlan, error) {
	present, err := Probe(root, verb, project.IgnoreFile)
	if err != nil {
		return IgnorePlan{}, err
	}
	if !present {
		return IgnorePlan{Status: StatusCreated, Data: []byte(IgnoreContent)}, nil
	}
	data, err := root.ReadFile(project.IgnoreFile, MaxStateBytes)
	if err != nil {
		return IgnorePlan{}, fmt.Errorf("%s: reading %s: %w", verb, project.IgnoreFile, UnwrapPath(err))
	}
	if IgnoresUpdates(data) {
		return IgnorePlan{Status: StatusCurrent}, nil
	}
	out := bytes.Clone(data)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	out = append(out, project.IgnoreLine+"\n"...)
	return IgnorePlan{Status: StatusUpdated, Data: out}, nil
}

// IgnoresUpdates reports whether the content of a .lds/.gitignore has a
// line that ignores the updates folder.
func IgnoresUpdates(data []byte) bool {
	for _, line := range bytes.Split(data, []byte("\n")) {
		switch string(bytes.TrimSpace(line)) {
		case "updates", "updates/", "/updates", "/updates/":
			return true
		}
	}
	return false
}

// Apply writes the plan. It creates the file, or replaces it atomically
// with its mode kept. A plan with StatusCurrent writes nothing.
func (p IgnorePlan) Apply(root *safefs.Root, verb string) error {
	switch p.Status {
	case StatusCreated:
		if err := root.MkdirAll(project.MarkerDir); err != nil {
			return WriteError(verb, project.MarkerDir, err)
		}
		if err := root.CreateExclusive(project.IgnoreFile, p.Data); err != nil {
			return WriteError(verb, project.IgnoreFile, err)
		}
	case StatusUpdated:
		if err := root.ReplaceAtomicKeepMode(project.IgnoreFile, p.Data); err != nil {
			return WriteError(verb, project.IgnoreFile, err)
		}
	default:
		return nil
	}
	return root.SyncDir(project.MarkerDir)
}

// EnsureIgnore plans and applies the change to project.IgnoreFile, and
// returns its status.
func EnsureIgnore(root *safefs.Root, verb string) (string, error) {
	p, err := PlanIgnore(root, verb)
	if err != nil {
		return "", err
	}
	return p.Status, p.Apply(root, verb)
}
