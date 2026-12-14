package templates

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/templates/history"
)

type lockEntry struct {
	path, sha string
	line      int
}

func TestRetainedBaseIntegrity(t *testing.T) {
	dir := t.TempDir()
	root, err := safefs.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte("# {{title}}\n\nA project override.\n")
	sha := Hash(raw)
	for range 2 {
		if err := SaveBase(root, ".lds/bases", raw); err != nil {
			t.Fatal(err)
		}
	}
	got, ok, err := LoadBase(root, ".lds/bases", sha)
	if err != nil || !ok || !bytes.Equal(got, raw) {
		t.Fatalf("retained base = %q, %v, %v", got, ok, err)
	}
	file := filepath.Join(dir, ".lds/bases", sha)
	if err := os.WriteFile(file, []byte("corrupt bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadBase(root, ".lds/bases", sha); err == nil {
		t.Fatal("corrupt base was accepted")
	}
	if err := SaveBase(root, ".lds/bases", raw); err == nil {
		t.Fatal("corrupt existing base was overwritten")
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != "corrupt bytes" {
		t.Fatalf("existing base changed: %q, %v", got, err)
	}
}

// readLock parses history.lock: one "path sha256" line for each shipped
// template version, sorted, with blank lines and "#" comments allowed.
func readLock(t *testing.T) []lockEntry {
	t.Helper()
	data, err := os.ReadFile("history.lock")
	if err != nil {
		t.Fatal(err)
	}
	var out []lockEntry
	sc := bufio.NewScanner(bytes.NewReader(data))
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, " ")
		if len(fields) != 2 || !strings.HasPrefix(fields[0], templatesDir+"/") || !history.IsHashName(fields[1]) {
			t.Fatalf("history.lock:%d: %q is not \"templates/<file> <sha256>\"", n, line)
		}
		out = append(out, lockEntry{path: fields[0], sha: fields[1], line: n})
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestHistoryLock_SortedAndUnique(t *testing.T) {
	lock := readLock(t)
	for i := 1; i < len(lock); i++ {
		a, b := lock[i-1], lock[i]
		if a.path+" "+a.sha >= b.path+" "+b.sha {
			t.Fatalf("history.lock:%d: lines are not sorted, or repeat", b.line)
		}
	}
}

// TestHistoryLock_HasEveryCurrentTemplate fails when a template under
// assets/templates/ (except skills/) changed or was added without its
// hash in history.lock. Add the new line; keep the old one, and copy the
// old bytes into history/ (see history/README.txt).
func TestHistoryLock_HasEveryCurrentTemplate(t *testing.T) {
	locked := map[string]bool{}
	for _, e := range readLock(t) {
		locked[e.path+" "+e.sha] = true
	}
	n := 0
	err := walkCurrent(func(name string, data []byte) {
		n++
		if line := name + " " + Hash(data); !locked[line] {
			t.Errorf("history.lock has no line %q", line)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("no current templates found")
	}
}

// TestHistoryLock_EveryHashResolves fails when a locked version is
// neither a current template nor a history file: its bytes are lost, and
// so is the merge base of every file rendered from it.
func TestHistoryLock_EveryHashResolves(t *testing.T) {
	for _, e := range readLock(t) {
		data, ok := ByHash(e.sha)
		if !ok {
			t.Errorf("history.lock:%d: %s %s is neither a current template nor a file in history/", e.line, e.path, e.sha)
			continue
		}
		if Hash(data) != e.sha {
			t.Errorf("history.lock:%d: ByHash returned bytes with another hash", e.line)
		}
	}
}

// TestHistoryFiles_NamedByHash checks every file in history/: a hash name
// must be the sha256 of the file's bytes, and every hash must be in the
// lock. Only README.txt and the package's Go files may have other names.
func TestHistoryFiles_NamedByHash(t *testing.T) {
	locked := map[string]bool{}
	for _, e := range readLock(t) {
		locked[e.sha] = true
	}
	entries, err := os.ReadDir("history")
	if err != nil {
		t.Fatal(err)
	}
	var onDisk []string
	for _, d := range entries {
		name := d.Name()
		switch {
		case history.IsHashName(name):
			onDisk = append(onDisk, name)
			data, err := os.ReadFile(filepath.Join("history", name))
			if err != nil {
				t.Fatal(err)
			}
			if got := Hash(data); got != name {
				t.Errorf("history/%s has sha256 %s", name, got)
			}
			if !locked[name] {
				t.Errorf("history/%s is not in history.lock", name)
			}
		case name == "README.txt", strings.HasSuffix(name, ".go"):
		default:
			t.Errorf("history/%s: a history file must be named by its sha256", name)
		}
	}
	// The embedded set is the set on disk.
	embedded, err := history.Names()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(embedded, onDisk) {
		t.Fatalf("embedded history %v, on disk %v", embedded, onDisk)
	}
}

func TestByHash(t *testing.T) {
	data, ok := ByHash(Hash([]byte("not a template")))
	if ok || data != nil {
		t.Fatal("ByHash found unknown bytes")
	}
	for _, bad := range []string{"", "sha256:" + strings.Repeat("a", 64), strings.Repeat("A", 64), "README.txt", "history.go"} {
		if _, ok := ByHash(bad); ok {
			t.Fatalf("ByHash(%q) = true", bad)
		}
	}
	tmpl, err := os.ReadFile(filepath.Join("..", "..", "assets", "templates", "readme-decisions.md"))
	if err != nil {
		t.Fatal(err)
	}
	got, ok := ByHash(Hash(tmpl))
	if !ok || !bytes.Equal(got, tmpl) {
		t.Fatal("ByHash does not find a current template")
	}
	got[0] = 'X'
	if again, _ := ByHash(Hash(tmpl)); again[0] != tmpl[0] {
		t.Fatal("ByHash returns the cached slice")
	}
	if _, ok := history.File("README.txt"); ok {
		t.Fatal("history.File serves README.txt")
	}
}

// TestVersions checks that Versions gives the bytes of each lock line of
// an asset, and nothing for an asset that the lock does not list.
func TestVersions(t *testing.T) {
	want := map[string][]string{}
	for _, e := range readLock(t) {
		want[e.path] = append(want[e.path], e.sha)
	}
	for asset, shas := range want {
		var got []string
		for _, data := range Versions(asset) {
			got = append(got, Hash(data))
		}
		if !slices.Equal(got, shas) {
			t.Errorf("Versions(%s) = %q, want %q", asset, got, shas)
		}
	}
	if got := Versions("templates/no-such.md"); got != nil {
		t.Errorf("Versions of an unknown asset = %d versions", len(got))
	}
}
