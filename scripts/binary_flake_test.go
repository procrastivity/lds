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

// The download retry of contrib/lib/binary-flake.sh, run against a fake
// curl. GitHub's release URLs answer 404 to a GET for a short time after a
// release is published, so the library retries a failed download. Tests set
// BF_RETRY_DELAY=0 so the retries cost no time. Needs bash on PATH.
func TestBinaryFlakeDownloadRetry(t *testing.T) {
	const body = "binary\n"
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(body)))

	tests := []struct {
		name      string
		failures  int  // GETs of SHA256SUMS that answer 404 before one succeeds
		fileURLs  bool // use file:// URLs for a directory that lacks SHA256SUMS
		wantOK    bool
		env       []string // extra environment, e.g. a bad BF_RETRY_MAX
		wantCalls int      // curl calls for SHA256SUMS (always checked)
		want      string   // substring of stderr
	}{
		{name: "404 then success", failures: 3, wantOK: true, wantCalls: 4, want: "retrying SHA256SUMS download in 0s (try 3 of 12): HTTP error, e.g. 404 just after publish"},
		{name: "bad BF_RETRY_MAX falls back to 12", failures: 1000, env: []string{"BF_RETRY_MAX=lots"}, wantOK: false, wantCalls: 13, want: "giving up on SHA256SUMS download"},
		{name: "empty BF_RETRY_MAX falls back to 12", failures: 3, env: []string{"BF_RETRY_MAX="}, wantOK: true, wantCalls: 4, want: "(try 3 of 12)"},
		{name: "BF_RETRY_MAX=0 means no retry", failures: 1000, env: []string{"BF_RETRY_MAX=0"}, wantOK: false, wantCalls: 1, want: "giving up on SHA256SUMS download after 0 retries: curl exit 22"},
		{name: "bad BF_RETRY_DELAY falls back to 6", failures: 1, env: []string{"BF_RETRY_DELAY=-1"}, wantOK: true, wantCalls: 2, want: "retrying SHA256SUMS download in 6s (try 1 of 12)"},
		{name: "always 404 fails with the error", failures: 1000, wantOK: false, wantCalls: 13, want: "error: could not download https://example.test/rel/SHA256SUMS"},
		{name: "missing file:// asset fails at once", fileURLs: true, wantOK: false, wantCalls: 1, want: "error: could not download file://"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			bin := filepath.Join(root, "bin")
			work := filepath.Join(root, "work")
			for _, d := range []string{bin, work} {
				if err := os.Mkdir(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			lib, err := os.ReadFile(filepath.Join("..", "contrib", "lib", "binary-flake.sh"))
			if err != nil {
				t.Fatal(err)
			}
			libPath := filepath.Join(root, "binary-flake.sh")
			if err := os.WriteFile(libPath, lib, 0o644); err != nil {
				t.Fatal(err)
			}
			// Fake curl, called as `curl -fsL ... -o OUT URL`. SHA256SUMS
			// answers 22 (HTTP error) for the first FAILURES calls, with
			// curl's own error line on stderr as real curl -S would print
			// (the library must not use -S); file:// URLs never exist.
			writeExecutable(t, filepath.Join(bin, "curl"), `#!/bin/sh
for a; do
	case "$prev" in -o) out=$a ;; esac
	prev=$a
	url=$a
done
case "$*" in *" -fsL "*|"-fsL "*) ;; *) echo "curl: (2) unexpected flags: $*" >&2; exit 2 ;; esac
case "$*" in *-S*|*" -fsSL"*) echo "curl: (22) The requested URL returned error: 404" >&2 ;; esac
name=${url##*/}
if [ "$name" = SHA256SUMS ]; then
	n=$(cat "$COUNT" 2>/dev/null || echo 0)
	n=$((n + 1))
	echo "$n" > "$COUNT"
	[ "$n" -gt "$FAILURES" ] || exit 22
	case "$url" in file://*) exit 37 ;; esac
	for a in $ASSETS; do echo "$SUM  $a"; done > "$out"
	exit 0
fi
case "$url" in file://*) exit 37 ;; esac
printf 'binary\n' > "$out"
`)
			// Fake sleep: the retry delay must not cost real time.
			writeExecutable(t, filepath.Join(bin, "sleep"), "#!/bin/sh\nexit 0\n")
			writeExecutable(t, filepath.Join(bin, "nix"), "#!/bin/sh\nfor last; do :; done\necho \"sri:$last\"\n")

			urlBase := "https://example.test/rel"
			failures := tt.failures
			if tt.fileURLs {
				urlBase = "file://" + filepath.Join(root, "nowhere")
				failures = 0
			}
			count := filepath.Join(root, "count")
			// Run under the strict mode the real callers use.
			script := `set -Eeuo pipefail; . "$LIB"; bf_asset_hashes "$URL_BASE" "$WORK"`
			cmd := exec.Command("bash", "-c", script)
			cmd.Env = append(os.Environ(),
				"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
				"LIB="+libPath, "URL_BASE="+urlBase, "WORK="+work,
				"COUNT="+count, fmt.Sprintf("FAILURES=%d", failures),
				"SUM="+sum, "ASSETS="+strings.Join(bfAssets(t, lib), " "),
				"BF_RETRY_DELAY=0",
			)
			cmd.Env = append(cmd.Env, tt.env...)
			var stdout, stderr strings.Builder
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err = cmd.Run()
			out := "stdout:\n" + stdout.String() + "stderr:\n" + stderr.String()
			if (err == nil) != tt.wantOK {
				t.Fatalf("err = %v, want ok = %v:\n%s", err, tt.wantOK, out)
			}
			if !strings.Contains(stderr.String(), tt.want) {
				t.Errorf("stderr lacks %q:\n%s", tt.want, out)
			}
			// stdout carries only HASH_ lines, and none on failure.
			for _, line := range strings.Split(strings.TrimSpace(stdout.String()), "\n") {
				if line != "" && !strings.HasPrefix(line, "HASH_") {
					t.Errorf("stdout has a non-HASH_ line %q:\n%s", line, out)
				}
			}
			if !tt.wantOK && stdout.Len() != 0 {
				t.Errorf("stdout is not empty on failure:\n%s", out)
			}
			// One line per retry: no curl error lines, no unknown flags.
			if strings.Contains(stderr.String(), "curl: (") {
				t.Errorf("stderr has a curl error line:\n%s", out)
			}
			if got, want := strings.Count(stderr.String(), "retrying SHA256SUMS download"), max(tt.wantCalls-1, 0); !tt.fileURLs && got != want {
				if tt.wantOK || tt.wantCalls > 1 {
					t.Errorf("retry lines = %d, want %d:\n%s", got, want, out)
				}
			}
			if tt.wantOK && !strings.Contains(stdout.String(), "sri:"+sum) {
				t.Errorf("no hash line for the assets:\n%s", out)
			}
			got, _ := os.ReadFile(count)
			if calls := strings.TrimSpace(string(got)); calls != fmt.Sprint(tt.wantCalls) {
				t.Errorf("SHA256SUMS curl calls = %q, want %d:\n%s", calls, tt.wantCalls, out)
			}
		})
	}
}

// bfAssets lists the asset file names the library publishes.
func bfAssets(t *testing.T, lib []byte) []string {
	t.Helper()
	var names []string
	in := false
	for _, line := range strings.Split(string(lib), "\n") {
		switch {
		case strings.HasPrefix(line, "declare -gA BF_ASSETS=("):
			in = true
		case in && line == ")":
			return names
		case in:
			if _, v, ok := strings.Cut(strings.TrimSpace(line), "]="); ok {
				names = append(names, v)
			}
		}
	}
	t.Fatal("BF_ASSETS not found in the library")
	return nil
}
