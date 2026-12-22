package scripts

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The README that contrib/promote-stable generates, from a local dry run with
// a fake nix. The refs are placeholders in this mode, so only the verb counts.
func TestPromoteStableDryRunReadme(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "lds")
	assets := filepath.Join(root, "assets")
	fakeBin := filepath.Join(root, "fakebin")
	for _, dir := range []string{assets, fakeBin} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// A dry run keeps its mktemp directory, so put it where the test removes it.
	tmp := t.TempDir()
	env := append(releaseTestEnv(root), "TMPDIR="+tmp,
		"PATH="+fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))

	git(t, env, root, "init", "-q", "-b", "main", work)
	copyPublishUnstable(t, work) // the library and the flake template
	script, err := os.ReadFile(filepath.Join("..", "contrib", "promote-stable"))
	if err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(work, "contrib", "promote-stable"), string(script))
	if err := os.WriteFile(filepath.Join(work, "flake.lock"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, env, work, "add", "-A")
	git(t, env, work, "commit", "-q", "-m", "one")

	var sums strings.Builder
	for _, name := range []string{"lds-linux-amd64", "lds-darwin-arm64"} {
		if err := os.WriteFile(filepath.Join(assets, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256([]byte(name)), name)
	}
	if err := os.WriteFile(filepath.Join(assets, "SHA256SUMS"), []byte(sums.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(fakeBin, "nix"), `#!/bin/sh
case "$*" in
*fromJSON*) echo aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa ;;
*currentSystem*) echo riscv64-linux ;;
"hash convert"*) echo "sha256-fake" ;;
esac
`)
	writeExecutable(t, filepath.Join(fakeBin, "nix-store"), "#!/bin/sh\nexit 0\n")

	cmd := exec.Command("bash", filepath.Join("contrib", "promote-stable"), "--dry-run", "--assets-dir", assets, "v1.2.3")
	cmd.Dir = work
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("promote-stable: %v\n%s", err, out)
	}
	found, err := filepath.Glob(filepath.Join(tmp, "*", "flake", "README.md"))
	if err != nil || len(found) != 1 {
		t.Fatalf("rendered READMEs = %v (%v), want one:\n%s", found, err, out)
	}
	readme, err := os.ReadFile(found[0])
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(readme), "nix profile add '"); n != 2 || strings.Contains(string(readme), "nix profile install") {
		t.Errorf("README has %d nix profile add commands, want 2 and no install:\n%s", n, readme)
	}
}
