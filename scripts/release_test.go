package scripts

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// contrib/release's tag arithmetic, run against a real git repository with a
// local bare repository for origin (no network). The gate tools are fakes
// that succeed, make is real and runs a three-target Makefile, and
// promote-stable is a stub that records its arguments, so a case shows only
// which tag the script computed and where it pushed it. Needs bash, git and
// make on PATH, and jq for the run-watch cases (the gh shim applies the
// script's --jq filter to canned JSON with it). The nix build never runs
// this test (flake.nix builds only subPackages, so the checkPhase skips
// scripts/).
//
// Ported from toolsmith's GitHub skeleton (assets/_forge/github/scripts/
// release_test.go). lds is GitHub-only and has no explicit-first-release or
// malformed-latest-tag guard, so the GitLab cases and the cases for those
// guards are left out. The bump arithmetic itself is in
// release_version_test.go.
//
// gh is a PATH shim too (see cliShim), so no case reaches a real forge: by
// default it fails like a CLI that is not logged in.

type releaseRepo struct {
	t      *testing.T
	env    []string
	work   string
	origin string
	log    string // promote-stable's recorded arguments
	bin    string // the PATH shims
	state  string // the gh shim's answers and call log
}

// releaseTestEnv is toolsmith's gitTestEnv: it inherits nothing that steers
// git or the scripts. A developer's GIT_CONFIG_GLOBAL (tag.gpgSign, say), an
// exported DIST, or a pre-commit hook's GIT_DIR would change what the cases
// see. lds's gitTestEnv (publish_unstable_test.go) does not filter yet.
func releaseTestEnv(root string) []string {
	var base []string
	for _, kv := range os.Environ() {
		// GITHUB_*, GH_TOKEN, CI and RUNNER_*: an Actions job exports these,
		// and a real gh would read them.
		if strings.HasPrefix(kv, "GIT_") || strings.HasPrefix(kv, "XDG_CONFIG_HOME=") ||
			strings.HasPrefix(kv, "GITHUB_") || strings.HasPrefix(kv, "GH_TOKEN=") ||
			strings.HasPrefix(kv, "RUNNER_") || strings.HasPrefix(kv, "CI=") {
			continue
		}
		// Parent make's flags and overrides must not steer fixture makes.
		if strings.HasPrefix(kv, "MAKEFLAGS=") || strings.HasPrefix(kv, "MFLAGS=") ||
			strings.HasPrefix(kv, "MAKELEVEL=") || strings.HasPrefix(kv, "MAKEOVERRIDES=") {
			continue
		}
		base = append(base, kv)
	}
	return append(base,
		"HOME="+root,
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "DIST=",
		// A forced CI run exports these; the gate cases must not inherit them.
		"LDS_UNSTABLE_FORCE=", "LDS_UNSTABLE_KEEP=",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
	)
}

func newReleaseRepo(t *testing.T) *releaseRepo {
	t.Helper()
	for _, tool := range []string{"bash", "git", "make"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not on PATH", tool)
		}
	}
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	// Every precondition tool the script checks for, except git and make.
	for _, tool := range []string{"git-cliff", "go", "golangci-lint", "shellcheck", "pre-commit", "curl", "nix"} {
		writeExecutable(t, filepath.Join(bin, tool), "#!/bin/sh\nexit 0\n")
	}
	r := &releaseRepo{
		t:      t,
		work:   filepath.Join(root, "work"),
		origin: filepath.Join(root, "origin.git"),
		log:    filepath.Join(root, "promote.log"),
		bin:    bin,
		state:  filepath.Join(root, "shim"),
	}
	if err := os.MkdirAll(r.state, 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(bin, "gh"), cliShim)
	r.env = append(releaseTestEnv(root), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"SHIM_STATE="+r.state, "SHIM_ORIGIN="+r.origin, "RELEASE_LOOKUP_TRIES=3", "RELEASE_LOOKUP_DELAY=0", "RELEASE_WATCH_INTERVAL=0")
	git(t, r.env, root, "init", "-q", "--bare", "-b", "main", r.origin)
	git(t, r.env, root, "init", "-q", "-b", "main", r.work)
	git(t, r.env, r.work, "remote", "add", "origin", r.origin)

	script, err := os.ReadFile(filepath.Join("..", "contrib", "release"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(r.work, "contrib"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(r.work, "contrib", "release"), string(script))
	writeExecutable(t, filepath.Join(r.work, "contrib", "promote-stable"),
		"#!/bin/sh\necho \"$*\" >> '"+r.log+"'\n")
	// release-notes must write $(DIST)/RELEASE_NOTES.md for the tag message.
	makefile := "DIST ?= dist\n.PHONY: check race release-notes\ncheck race:\n\t@true\n" +
		"release-notes:\n\t@mkdir -p $(DIST) && echo '## [$(TAG)] notes' > $(DIST)/RELEASE_NOTES.md\n"
	if err := os.WriteFile(filepath.Join(r.work, "Makefile"), []byte(makefile), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.work, ".gitignore"), []byte("dist/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r.env, r.work, "add", "-A")
	r.commit("chore: start")
	git(t, r.env, r.work, "push", "-q", "origin", "main")
	return r
}

func (r *releaseRepo) commit(msg string) {
	r.t.Helper()
	git(r.t, r.env, r.work, "commit", "-q", "--allow-empty", "-m", msg)
}

func (r *releaseRepo) release(args ...string) (string, int) {
	r.t.Helper()
	cmd := exec.Command("bash", append([]string{filepath.Join("contrib", "release")}, args...)...)
	cmd.Dir = r.work
	cmd.Env = r.env
	out, err := cmd.CombinedOutput()
	if ee, ok := err.(*exec.ExitError); ok {
		return string(out), ee.ExitCode()
	} else if err != nil {
		r.t.Fatal(err)
	}
	return string(out), 0
}

func (r *releaseRepo) localTags() []string {
	return strings.Fields(git(r.t, r.env, r.work, "tag", "--list"))
}

func (r *releaseRepo) originTags() []string {
	return strings.Fields(git(r.t, r.env, r.work, "--git-dir", r.origin, "tag", "--list"))
}

// T33's flow: a baseline v0.0.0 that exists only locally counts as the
// latest release, so --patch cuts v0.0.1; only the new tag is pushed.
func TestReleaseBumpFromLocalBaseline(t *testing.T) {
	r := newReleaseRepo(t)
	git(t, r.env, r.work, "tag", "v0.0.0")
	r.commit("feat: first change")
	out, code := r.release("--patch")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	if !strings.Contains(out, "Releasing v0.0.0 -> v0.0.1") {
		t.Errorf("did not bump from the baseline:\n%s", out)
	}
	if got := r.originTags(); strings.Join(got, " ") != "v0.0.1" {
		t.Errorf("origin tags = %v, want only [v0.0.1] (the baseline stays local)", got)
	}
	if logged, _ := os.ReadFile(r.log); !strings.Contains(string(logged), "v0.0.1") {
		t.Errorf("promote-stable was not run for v0.0.1: %q", logged)
	}
}

// An explicit tag must be plain vX.Y.Z (cliff's tag_pattern and the stamp
// agree on that namespace).
func TestReleaseExplicitTagMustBePlain(t *testing.T) {
	for _, tag := range []string{"v1.2.3-rc1", "v1.2"} {
		t.Run(tag, func(t *testing.T) {
			r := newReleaseRepo(t)
			out, code := r.release(tag)
			if code != 1 {
				t.Fatalf("exit %d, want 1:\n%s", code, out)
			}
			if !strings.Contains(out, "Usage: contrib/release") {
				t.Errorf("no usage text:\n%s", out)
			}
			if got := r.localTags(); len(got) != 0 {
				t.Errorf("tags created: %v", got)
			}
		})
	}
}

// --- Watching the CI run ---

// cliShim stands in for gh. A call is keyed by its first two
// arguments (run-list, run-watch, ...) and its whole argv is appended to
// $SHIM_STATE/calls. The key's answers are the files $SHIM_STATE/KEY.1,
// KEY.2, ... holding what the real CLI would print: call N prints file N
// (the last file repeats), through jq -r when the call has a --jq argument,
// so the script's own filter runs against real-shaped JSON. It then exits
// with KEY.rc (default 0). A key with no files and no .rc exits 1, like a
// CLI that is not logged in. KEY.sleep makes the call wait first, so a test
// can interrupt it. Each call also records the tags origin has at that
// moment in $SHIM_STATE/origin-tags, to show what came before the push.
const cliShim = `#!/bin/sh
d="$SHIM_STATE"
key="$1-$2"
echo "$(basename "$0") $*" >> "$d/calls"
echo "$key $(git --git-dir="$SHIM_ORIGIN" tag --list | tr '\n' ' ')" >> "$d/origin-tags"
n=$(cat "$d/$key.count" 2>/dev/null || echo 0)
n=$((n + 1))
echo "$n" > "$d/$key.count"
m=$(ls "$d" | grep -c "^$key\\.[0-9][0-9]*$")
if [ "$m" -eq 0 ] && [ ! -f "$d/$key.rc" ]; then exit 1; fi
[ "$n" -le "$m" ] || n=$m
filter=""
prev=""
for a in "$@"; do
	[ "$prev" != "--jq" ] || filter="$a"
	prev="$a"
done
[ ! -f "$d/$key.sleep" ] || sleep "$(cat "$d/$key.sleep")"
if [ -f "$d/$key.$n" ]; then
	if [ -n "$filter" ]; then jq -r "$filter" < "$d/$key.$n" || exit 1; else cat "$d/$key.$n"; fi
fi
if [ -f "$d/$key.rc" ]; then exit "$(cat "$d/$key.rc")"; fi
exit 0
`

func needJQ(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq not on PATH")
	}
}

// shim sets the answers of one shim call key (see cliShim).
func (r *releaseRepo) shim(key string, answers ...string) {
	r.t.Helper()
	for i, a := range answers {
		name := filepath.Join(r.state, key+"."+string(rune('1'+i)))
		if err := os.WriteFile(name, []byte(a), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
}

func (r *releaseRepo) shimFile(key, ext, content string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.state, key+"."+ext), []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *releaseRepo) shimRC(key, rc string)      { r.t.Helper(); r.shimFile(key, "rc", rc) }
func (r *releaseRepo) shimSleep(key, secs string) { r.t.Helper(); r.shimFile(key, "sleep", secs) }

func (r *releaseRepo) calls() string {
	b, _ := os.ReadFile(filepath.Join(r.state, "calls"))
	return string(b)
}

// originTagsAtCalls returns, for each shim call of key, the tags origin had
// when it was made.
func (r *releaseRepo) originTagsAtCalls(key string) []string {
	b, _ := os.ReadFile(filepath.Join(r.state, "origin-tags"))
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if rest, ok := strings.CutPrefix(l, key+" "); ok {
			out = append(out, strings.TrimSpace(rest))
		}
	}
	return out
}

func (r *releaseRepo) promoteLog() string {
	b, _ := os.ReadFile(r.log)
	return strings.TrimSpace(string(b))
}

func (r *releaseRepo) sha(rev string) string {
	r.t.Helper()
	return strings.TrimSpace(git(r.t, r.env, r.work, "rev-parse", rev+"^{commit}"))
}

// forgeCase holds what differs between toolsmith's two forge overlays: the
// CLI, the JSON its shim serves, and the words the script prints. lds has
// only the GitHub one; the struct stays so the cases diff easily against
// toolsmith's.
type forgeCase struct {
	cli         string
	dispatchKey string // the shim key of the start of the unstable run
	listKey     string
	watchKey    string
	runs        func(ids ...int) string // a run list, newest first, as the CLI prints it
	dispatchOut string                  // what starting the unstable run prints
	watchPass   func(r *releaseRepo)
	watchFail   func(r *releaseRepo)
	watchLost   func(r *releaseRepo)
	watchHang   func(r *releaseRepo)
	blockTitle  string                                    // the release run block's heading, up to the tag
	failedWords string                                    // the start of the error line for a failed release run
	unstFailed  string                                    // the error line for a failed unstable run
	listFlags   func(r *releaseRepo, tag string) []string // flags of the release run lookup
}

func jsonList(entry func(id int) string, ids []int) string {
	var parts []string
	for _, id := range ids {
		parts = append(parts, entry(id))
	}
	return "[" + strings.Join(parts, ",") + "]\n"
}

// currentForge returns the GitHub case (toolsmith picks the overlay from
// the script).
func currentForge(t *testing.T) forgeCase {
	t.Helper()
	view := func(concl string) string { return `{"status":"completed","conclusion":"` + concl + `"}` + "\n" }
	return forgeCase{
		cli:         "gh",
		dispatchKey: "workflow-run",
		listKey:     "run-list",
		watchKey:    "run-watch",
		runs: func(ids ...int) string {
			return jsonList(func(id int) string {
				return fmt.Sprintf(`{"databaseId":%d,"url":"https://github.com/own/tool/actions/runs/%d","createdAt":"2026-12-10T12:00:00Z"}`, id, id)
			}, ids)
		},
		dispatchOut: "https://github.com/own/tool/actions/runs/777\n",
		watchPass:   func(r *releaseRepo) { r.shimRC("run-watch", "0") },
		watchFail: func(r *releaseRepo) {
			r.shimRC("run-watch", "1")
			r.shim("run-view", view("failure"))
		},
		watchLost: func(r *releaseRepo) {
			r.shimRC("run-watch", "1")
			r.shimRC("run-view", "1")
		},
		watchHang: func(r *releaseRepo) {
			r.shimRC("run-watch", "0")
			r.shimSleep("run-watch", "30")
		},
		blockTitle:  "Release run (release.yml on ",
		failedWords: "error: release.yml failed for ",
		unstFailed:  "error: unstable.yml failed for origin/main",
		listFlags: func(r *releaseRepo, tag string) []string {
			return []string{"--workflow release.yml", "--event push --branch " + tag, "--commit " + r.sha(tag)}
		},
	}
}

// stableRepo is a repository one commit past a pushed v0.0.0, ready for
// --patch (which cuts v0.0.1). The shim lists run 4100 before the push (the
// floor) and 4242 after it: the release run.
func stableRepo(t *testing.T, f forgeCase) *releaseRepo {
	t.Helper()
	needJQ(t)
	r := newReleaseRepo(t)
	git(t, r.env, r.work, "tag", "v0.0.0")
	r.commit("feat: first change")
	r.shim(f.listKey, f.runs(4100), f.runs(4242, 4100))
	return r
}

func wantContains(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("output lacks %q:\n%s", w, out)
		}
	}
}

func wantAbsent(t *testing.T, out string, nots ...string) {
	t.Helper()
	for _, n := range nots {
		if strings.Contains(out, n) {
			t.Errorf("output has %q:\n%s", n, out)
		}
	}
}

// watchCalled reports whether the script called the CLI's watch.
func (r *releaseRepo) watchCalled(f forgeCase) bool {
	return strings.Contains(r.calls(), " "+f.watchKey[strings.Index(f.watchKey, "-")+1:]+" ")
}

// A release whose run passes prints the run block, watches, and then asks
// promote-stable for a short wait: only CDN lag is left. The lookup names
// the tag's commit and ref, and takes only a run newer than the one that
// existed before the push.
func TestReleaseWatchSuccess(t *testing.T) {
	f := currentForge(t)
	r := stableRepo(t, f)
	f.watchPass(r)
	out, code := r.release("--patch")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	wantContains(t, out, f.blockTitle+"v0.0.1)", "4242", "https://", "Watching the release run. Ctrl-C stops the watch, not the run.")
	wantContains(t, out, "gh run watch 4242")
	if got := r.promoteLog(); got != "--wait 120 v0.0.1" {
		t.Errorf("promote-stable ran as %q, want %q", got, "--wait 120 v0.0.1")
	}
	calls := r.calls()
	wantContains(t, calls, f.listFlags(r, "v0.0.1")...)
	wantContains(t, calls, "run watch 4242 --exit-status --compact --interval 15")
	// The floor query comes first, before the tag exists on origin; the
	// lookup comes after the push.
	at := r.originTagsAtCalls(f.listKey)
	if len(at) < 2 {
		t.Fatalf("want a floor query and a lookup, got %d list calls:\n%s", len(at), calls)
	}
	if at[0] != "" {
		t.Errorf("the floor was taken after the tag push (origin had %q)", at[0])
	}
	if at[len(at)-1] != "v0.0.1" {
		t.Errorf("the lookup ran before the tag push (origin had %q)", at[len(at)-1])
	}
}

// With no earlier run (the first release of a new tool) the floor query
// prints nothing, the floor is 0, and the first run is found.
func TestReleaseWatchWithNoEarlierRun(t *testing.T) {
	f := currentForge(t)
	r := stableRepo(t, f)
	r.shim(f.listKey, "[]\n", f.runs(4242))
	f.watchPass(r)
	out, code := r.release("--patch")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	wantContains(t, out, f.blockTitle+"v0.0.1)", "4242")
	if got := r.promoteLog(); got != "--wait 120 v0.0.1" {
		t.Errorf("promote-stable ran as %q, want %q", got, "--wait 120 v0.0.1")
	}
}

// A failed run stops the script at once: no promote-stable, an error with
// the run, the log command and the resume command; the tag stays pushed.
func TestReleaseWatchFailure(t *testing.T) {
	f := currentForge(t)
	r := stableRepo(t, f)
	f.watchFail(r)
	out, code := r.release("--patch")
	if code != 1 {
		t.Fatalf("exit %d, want 1:\n%s", code, out)
	}
	wantContains(t, out, f.failedWords+"v0.0.1; stable was not moved.", "web: https://", "4242",
		"The tag v0.0.1 is pushed.", "contrib/promote-stable --wait 1800 v0.0.1")
	wantContains(t, out, "log: gh run view 4242 --log-failed")
	if got := r.promoteLog(); got != "" {
		t.Errorf("promote-stable ran after a failed run: %q", got)
	}
	if got := r.originTags(); strings.Join(got, " ") != "v0.0.1" {
		t.Errorf("origin tags = %v, want [v0.0.1]", got)
	}
}

// The run lookup retries while the answer has no newer run, then finds it.
func TestReleaseWatchLookupRetries(t *testing.T) {
	f := currentForge(t)
	r := stableRepo(t, f)
	r.shim(f.listKey, f.runs(4100), f.runs(4100), f.runs(4242, 4100))
	f.watchPass(r)
	out, code := r.release("--patch")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	wantContains(t, out, f.blockTitle+"v0.0.1)")
	if got := r.promoteLog(); got != "--wait 120 v0.0.1" {
		t.Errorf("promote-stable ran as %q", got)
	}
}

// A tag deleted and cut again on the same commit has an older run on that
// commit. The lookup must not take it for the new run: it sees only runs
// newer than the floor, so with no new run it falls back to the asset poll.
func TestReleaseWatchIgnoresOlderRunOfTheSameCommit(t *testing.T) {
	f := currentForge(t)
	r := stableRepo(t, f)
	// The old run 4100 is the newest run before the push and is still the
	// only run the lookup sees.
	r.shim(f.listKey, f.runs(4100), f.runs(4100))
	f.watchFail(r) // would fail the release, if the old run were taken
	out, code := r.release("--patch")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	wantContains(t, out, "could not find the release run")
	wantAbsent(t, out, f.blockTitle, "stable was not moved")
	if r.watchCalled(f) {
		t.Errorf("the old run was watched:\n%s", r.calls())
	}
	if got := r.promoteLog(); got != "--wait 1800 v0.0.1" {
		t.Errorf("promote-stable ran as %q, want the long wait", got)
	}
}

// When the CLI cannot give the run, the asset poll decides alone, as before
// the script watched: the long wait, a note, and no watch.
func TestReleaseWatchFallsBackToAssetPoll(t *testing.T) {
	f := currentForge(t)
	cases := []struct {
		name  string
		setup func(t *testing.T, r *releaseRepo)
		note  string
	}{
		{"lookup miss", func(_ *testing.T, r *releaseRepo) { r.shim(f.listKey, f.runs(4100), "") }, "could not find the release run"},
		{"floor query error (not logged in)", func(_ *testing.T, r *releaseRepo) { r.shimRC(f.listKey, "1") }, "could not find the release run"},
		{"CLI missing", func(t *testing.T, r *releaseRepo) {
			// PATH with the real tools but no gh.
			dir := t.TempDir()
			for _, tool := range []string{"bash", "sh", "git", "make", "sed", "grep", "date", "sleep", "cat", "dirname", "basename", "mkdir", "rm", "mktemp", "tr", "ls", "env", "uname", "true", "false"} {
				if p, err := exec.LookPath(tool); err == nil {
					_ = os.Symlink(p, filepath.Join(dir, tool))
				}
			}
			for _, tool := range []string{"git-cliff", "go", "golangci-lint", "shellcheck", "pre-commit", "curl", "nix"} {
				_ = os.Symlink(filepath.Join(r.bin, tool), filepath.Join(dir, tool))
			}
			r.env = append(r.env, "PATH="+dir)
		}, "'" + f.cli + "' not found on PATH"},
		{"watch cannot tell", func(_ *testing.T, r *releaseRepo) { f.watchLost(r) }, "could not tell how the run ended"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := stableRepo(t, f)
			c.setup(t, r)
			out, code := r.release("--patch")
			if code != 0 {
				t.Fatalf("exit %d, want 0:\n%s", code, out)
			}
			wantContains(t, out, c.note, "Once released:")
			if got := r.promoteLog(); got != "--wait 1800 v0.0.1" {
				t.Errorf("promote-stable ran as %q, want the long wait", got)
			}
		})
	}
}

// --no-watch never calls the CLI and keeps the long asset poll.
func TestReleaseNoWatch(t *testing.T) {
	f := currentForge(t)
	r := stableRepo(t, f)
	f.watchFail(r)
	out, code := r.release("--no-watch", "--patch")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	wantContains(t, out, "Watch the run:")
	wantAbsent(t, out, "Watching the release run")
	if c := r.calls(); c != "" {
		t.Errorf("--no-watch called the CLI:\n%s", c)
	}
	if got := r.promoteLog(); got != "--wait 1800 v0.0.1" {
		t.Errorf("promote-stable ran as %q, want the long wait", got)
	}
}

// Only a release from main can resume with promote-stable, which refuses a
// tag that is not on main. A release from a side branch is still watched,
// but prints no resume command and never promotes.
func TestReleaseWatchFromSideBranch(t *testing.T) {
	f := currentForge(t)
	for _, outcome := range []string{"fails", "passes"} {
		t.Run(outcome, func(t *testing.T) {
			r := stableRepo(t, f)
			git(t, r.env, r.work, "checkout", "-q", "-b", "side")
			if outcome == "fails" {
				f.watchFail(r)
			} else {
				f.watchPass(r)
			}
			out, code := r.release("--patch")
			wantAbsent(t, out, "resume", "Resume", "contrib/promote-stable")
			wantContains(t, out, f.blockTitle+"v0.0.1)", "Watching the release run")
			if got := r.promoteLog(); got != "" {
				t.Errorf("promote-stable ran for a side-branch release: %q", got)
			}
			if outcome == "fails" {
				if code != 1 {
					t.Fatalf("exit %d, want 1:\n%s", code, out)
				}
				wantContains(t, out, "Stable does not move for a release from 'side'.")
			} else {
				if code != 0 {
					t.Fatalf("exit %d, want 0:\n%s", code, out)
				}
				wantContains(t, out, "released from 'side', not main, so stable was not moved")
			}
		})
	}
}

// startInterruptible starts contrib/release in its own process group, waits
// until ready reports true, sends SIGINT to the group (as a terminal does)
// and returns the output and the exit code.
func (r *releaseRepo) interrupt(ready func(out string) bool, args ...string) (string, int) {
	r.t.Helper()
	outFile := filepath.Join(r.t.TempDir(), "out")
	of, err := os.Create(outFile)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = of.Close() }()
	cmd := exec.Command("bash", append([]string{filepath.Join("contrib", "release")}, args...)...)
	cmd.Dir = r.work
	cmd.Env = r.env
	cmd.Stdout, cmd.Stderr = of, of
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		r.t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	deadline := time.Now().Add(30 * time.Second)
	for {
		b, _ := os.ReadFile(outFile)
		if ready(string(b)) {
			break
		}
		if time.Now().After(deadline) {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			r.t.Fatalf("the script never got ready:\n%s", b)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGINT); err != nil {
		r.t.Fatal(err)
	}
	code := 0
	select {
	case err := <-done:
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else if err != nil {
			r.t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		r.t.Fatal("the script ignored SIGINT")
	}
	b, _ := os.ReadFile(outFile)
	return string(b), code
}

// Ctrl-C during the watch stops the script, says the run keeps going, and
// prints the resume command. SIGINT goes to the whole process group, as a
// terminal sends it.
func TestReleaseWatchInterrupt(t *testing.T) {
	f := currentForge(t)
	r := stableRepo(t, f)
	f.watchHang(r)
	out, code := r.interrupt(func(out string) bool {
		return strings.Contains(out, "Watching the release run") && r.watchCalled(f)
	}, "--patch")
	if code != 130 {
		t.Errorf("exit = %d, want 130:\n%s", code, out)
	}
	wantContains(t, out, "Stopped watching. The run keeps going.", "contrib/promote-stable --wait 1800 v0.0.1")
	if got := r.promoteLog(); got != "" {
		t.Errorf("promote-stable ran after Ctrl-C: %q", got)
	}
}

// Ctrl-C during the run lookup, which can take a minute after the push,
// prints the same message.
func TestReleaseInterruptDuringLookup(t *testing.T) {
	f := currentForge(t)
	r := stableRepo(t, f)
	r.shim(f.listKey, f.runs(4100), f.runs(4100))
	r.env = append(r.env, "RELEASE_LOOKUP_TRIES=5", "RELEASE_LOOKUP_DELAY=30")
	out, code := r.interrupt(func(string) bool {
		return strings.Count(r.calls(), " list ") >= 2
	}, "--patch")
	if code != 130 {
		t.Errorf("exit = %d, want 130:\n%s", code, out)
	}
	wantContains(t, out, "Stopped watching. The run keeps going.", "contrib/promote-stable --wait 1800 v0.0.1")
	if got := r.promoteLog(); got != "" {
		t.Errorf("promote-stable ran after Ctrl-C: %q", got)
	}
}

// The unstable track: start the run, find it, watch it.
func TestReleaseUnstableWatch(t *testing.T) {
	f := currentForge(t)
	cases := []struct {
		name  string
		setup func(r *releaseRepo)
		args  []string
		code  int
		want  []string
		not   []string
		watch bool
	}{
		{
			"success", func(r *releaseRepo) { r.shim(f.dispatchKey, f.dispatchOut); f.watchPass(r) }, nil, 0,
			[]string{"Unstable ", "777", "The unstable ", "Published:", "newest unstable-"},
			nil, true,
		},
		{
			"failure", func(r *releaseRepo) { r.shim(f.dispatchKey, f.dispatchOut); f.watchFail(r) }, nil, 1,
			[]string{f.unstFailed, "nothing was published", "web: https://"},
			[]string{"Published:"},
			true,
		},
		{
			"watch cannot tell", func(r *releaseRepo) { r.shim(f.dispatchKey, f.dispatchOut); f.watchLost(r) }, nil, 0,
			[]string{"could not tell how", "keeps going. See https://"},
			[]string{"Published:"},
			true,
		},
		{"run found by lookup, newer than the floor", func(r *releaseRepo) {
			r.shim(f.dispatchKey, "")
			r.shim(f.listKey, f.runs(4100), f.runs(4242, 4100))
			f.watchPass(r)
		}, []string{"--force-unstable", "--keep", "3"}, 0, []string{"Unstable ", "4242", "Published:"}, nil, true},
		{"only an older run exists", func(r *releaseRepo) {
			r.shim(f.dispatchKey, "")
			r.shim(f.listKey, f.runs(4100), f.runs(4100))
			f.watchFail(r)
		}, nil, 0, []string{"could not find the", "Started the unstable ", "Watch it:"}, []string{"Published:", "4100"}, false},
		{"floor query fails", func(r *releaseRepo) {
			r.shim(f.dispatchKey, "")
			r.shimRC(f.listKey, "1")
		}, nil, 0, []string{"could not find the", "Started the unstable ", "Watch it:"}, []string{"Published:"}, false},
		{
			"--no-watch starts and exits", func(r *releaseRepo) { r.shim(f.dispatchKey, f.dispatchOut); f.watchFail(r) },
			[]string{"--no-watch"},
			0,
			[]string{"Started the unstable ", "Watch it:"},
			[]string{"Published:", "Watching"},
			false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			needJQ(t)
			r := newReleaseRepo(t)
			c.setup(r)
			args := c.args
			if len(args) == 0 || args[0] == "--no-watch" {
				args = append(append([]string{}, args...), "--unstable")
			}
			out, code := r.release(args...)
			if code != c.code {
				t.Fatalf("exit %d, want %d:\n%s", code, c.code, out)
			}
			wantContains(t, out, c.want...)
			wantAbsent(t, out, c.not...)
			if watched := r.watchCalled(f); watched != c.watch {
				t.Errorf("watched = %v, want %v:\n%s", watched, c.watch, r.calls())
			}
			if got := r.originTags(); len(got) != 0 {
				t.Errorf("--unstable pushed tags: %v", got)
			}
		})
	}
}

// The unstable lookup asks only for dispatch runs on main of the unstable
// workflow.
func TestReleaseUnstableLookupFlags(t *testing.T) {
	f := currentForge(t)
	needJQ(t)
	r := newReleaseRepo(t)
	r.shim(f.dispatchKey, "")
	r.shim(f.listKey, f.runs(4100), f.runs(4242, 4100))
	f.watchPass(r)
	if out, code := r.release("--unstable"); code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	wantContains(t, r.calls(), "run list --workflow unstable.yml --limit 1", "run list --workflow unstable.yml --event workflow_dispatch --branch main")
}

// Ctrl-C during the floor query, before the run is started, must not say a
// run keeps going: nothing has started.
func TestReleaseUnstableInterruptBeforeDispatch(t *testing.T) {
	f := currentForge(t)
	needJQ(t)
	r := newReleaseRepo(t)
	r.shim(f.dispatchKey, f.dispatchOut)
	r.shim(f.listKey, f.runs(4100))
	r.shimSleep(f.listKey, "30")
	out, _ := r.interrupt(func(string) bool {
		return strings.Contains(r.calls(), " list ")
	}, "--unstable")
	wantAbsent(t, out, "keeps going", "Stopped watching")
	if strings.Contains(r.calls(), f.cli+" "+strings.ReplaceAll(f.dispatchKey, "-", " ")) {
		t.Errorf("the run was started after Ctrl-C:\n%s", r.calls())
	}
}

// Ctrl-C on --unstable says the run keeps going and prints where it is.
func TestReleaseUnstableInterrupt(t *testing.T) {
	f := currentForge(t)
	needJQ(t)
	r := newReleaseRepo(t)
	r.shim(f.dispatchKey, f.dispatchOut)
	f.watchHang(r)
	out, code := r.interrupt(func(out string) bool {
		return strings.Contains(out, "Watching the unstable") && r.watchCalled(f)
	}, "--unstable")
	if code != 130 {
		t.Errorf("exit = %d, want 130:\n%s", code, out)
	}
	wantContains(t, out, "Stopped watching. The run keeps going.", "/777")
}
