package check

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
)

// The codes of the git state of the recovery bundles.
const (
	codeStateUpdatesNotIgnored = "state.updates-not-ignored"
	codeStateUpdatesTracked    = "state.updates-tracked"
)

// checkUpdatesState reports recovery bundles that git can take in. A
// bundle under .lds/updates/ is local: git history holds both sides once
// the update is committed. Both findings are advisory.
//
//   - codeStateUpdatesNotIgnored: no ignore rule covers .lds/updates/. A
//     rule in .lds/.gitignore or in a .gitignore above it counts.
//   - codeStateUpdatesTracked: git tracks files in .lds/updates/. An
//     ignore rule does not untrack them.
//
// Outside a git work tree, or when git is not on the machine, the check
// adds nothing.
func checkUpdatesState(r *Report, t *safefs.Root) {
	dir := project.UpdatesDir + "/"
	cmd := exec.Command("git", "-C", t.Path(), "check-ignore", "-q", "--no-index", "--", dir)
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		r.Add(Finding{
			Code: codeStateUpdatesNotIgnored, Severity: Advisory, Path: project.IgnoreFile,
			Message: fmt.Sprintf("git does not ignore %s, which holds the local recovery bundles of lds template update and lds asset update; run lds init, or add the line %s to %s",
				dir, project.IgnoreLine, project.IgnoreFile),
		})
	default:
		return // no git, or no work tree
	}

	cmd = exec.Command("git", "-C", t.Path(), "ls-files", "-z", "--", ":(literal)"+project.UpdatesDir)
	var out bytes.Buffer
	cmd.Stdout = &out
	if cmd.Run() != nil {
		return
	}
	n := strings.Count(out.String(), "\x00")
	if n == 0 {
		return
	}
	r.Add(Finding{
		Code: codeStateUpdatesTracked, Severity: Advisory, Path: project.UpdatesDir,
		Message: fmt.Sprintf("git tracks %d file(s) in %s; recovery bundles are local, so run git rm -r --cached %s and commit",
			n, dir, project.UpdatesDir),
	})
}
