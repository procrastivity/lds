package surveyverb

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/procrastivity/lds/internal/ldserr"
)

// Codes of the failures that the verb raises itself. The survey package
// gives survey.CodeInvalid.
const (
	// CodeNotGit is a root that is not in a git work tree.
	CodeNotGit = "refusal.not-git"
	// CodeGit is a git command that fails.
	CodeGit = "internal.git"
)

// git runs git in dir and returns its stdout. An exit error is returned
// as *exec.ExitError with the stderr text in the message.
func git(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return out.Bytes(), &gitError{exit: ee.ExitCode(), msg: strings.TrimSpace(errb.String())}
		}
		return nil, err
	}
	return out.Bytes(), nil
}

type gitError struct {
	exit int
	msg  string
}

func (e *gitError) Error() string { return fmt.Sprintf("git exit %d: %s", e.exit, e.msg) }

func gitFailure(args []string, err error) error {
	return ldserr.New(CodeGit, fmt.Sprintf("git %s: %v", strings.Join(args, " "), err))
}

// checkWorkTree refuses a root that is not in a git work tree.
func checkWorkTree(root string) error {
	out, err := git(root, "rev-parse", "--is-inside-work-tree")
	var ge *gitError
	switch {
	case err == nil && strings.TrimSpace(string(out)) == "true":
		return nil
	case err == nil || (errors.As(err, &ge) && strings.Contains(ge.msg, "not a git repository")):
		return ldserr.New(CodeNotGit, "the survey needs a git work tree; run git init, or run lds in the repository")
	}
	return gitFailure([]string{"rev-parse", "--is-inside-work-tree"}, err)
}

// listFiles returns the paths that git lists, relative to root.
func listFiles(root string, others bool) ([]string, error) {
	args := []string{"ls-files", "-z"}
	if others {
		args = append(args, "--others", "--exclude-standard")
	}
	out, err := git(root, args...)
	if err != nil {
		return nil, gitFailure(args, err)
	}
	var files []string
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			files = append(files, p)
		}
	}
	return files, nil
}

// head returns the short hash of HEAD, or "" when there is no commit.
func head(root string) (string, error) {
	args := []string{"rev-parse", "--verify", "--quiet", "--short", "HEAD"}
	out, err := git(root, args...)
	var ge *gitError
	if errors.As(err, &ge) && ge.exit == 1 && ge.msg == "" {
		return "", nil
	}
	if err != nil {
		return "", gitFailure(args, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// dirty reports whether the work tree has changes, outside the survey's
// own folder.
func dirty(root, surveyDir string) (bool, error) {
	args := []string{"status", "--porcelain", "-z", "--", ".", ":(exclude)" + surveyDir}
	out, err := git(root, args...)
	if err != nil {
		return false, gitFailure(args, err)
	}
	return len(bytes.TrimSpace(out)) > 0, nil
}
