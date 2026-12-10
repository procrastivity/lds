package shape

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
)

func newRoot(t *testing.T) (*safefs.Root, string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r, err := safefs.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return r, dir
}

func writeManifest(t *testing.T, dir, body string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(File))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var le *ldserr.Error
	if !errors.As(err, &le) || le.Code != code {
		t.Fatalf("err = %v, want a %s error", err, code)
	}
}

func TestLoad_Missing(t *testing.T) {
	r, _ := newRoot(t)
	m, present, err := Load(r, "shape scan")
	if err != nil || present {
		t.Fatalf("Load = %v, %v, %v; want absent", m, present, err)
	}
	if m.Version != Version || m.Sources == nil || len(m.Sources) != 0 {
		t.Fatalf("Load = %+v, want an empty manifest", m)
	}
	data, present, err := Read(r, "shape scan")
	if data != nil || present || err != nil {
		t.Fatalf("Read = %q, %v, %v; want absent", data, present, err)
	}
}

func TestLoad_Present(t *testing.T) {
	r, dir := newRoot(t)
	writeManifest(t, dir, validManifest)
	m, present, err := Load(r, "shape scan")
	if err != nil || !present {
		t.Fatalf("Load = %v, %v, %v", m, present, err)
	}
	if len(m.Sources) != 2 || len(m.Entries) != 2 || len(m.Excluded) != 1 {
		t.Fatalf("Load = %+v", m)
	}
}

func TestLoad_Invalid(t *testing.T) {
	r, dir := newRoot(t)
	writeManifest(t, dir, "version: 2\nsources: {}\n")
	_, present, err := Load(r, "shape scan")
	wantCode(t, err, CodeManifestInvalid)
	if !present || !strings.Contains(err.Error(), filepath.Join(dir, filepath.FromSlash(File))+":1:") {
		t.Fatalf("err = %v, present = %v; want the file and line named", err, present)
	}
}

func TestLoad_TooLarge(t *testing.T) {
	r, dir := newRoot(t)
	writeManifest(t, dir, strings.Repeat("#", scaffold.MaxStateBytes+1))
	_, _, err := Load(r, "shape scan")
	wantCode(t, err, CodeManifestInvalid)
	if !strings.Contains(err.Error(), "size limit") {
		t.Fatalf("err = %v, want the size limit named", err)
	}
}

func TestLoad_Symlinks(t *testing.T) {
	for _, tt := range []struct {
		name string
		link string // the path below the root that is a symlink
		to   string
	}{
		{"the manifest", File, "real.yaml"},
		{"the workspace folder", Dir, "real"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, dir := newRoot(t)
			writeManifest(t, dir, validManifest)
			link := filepath.Join(dir, filepath.FromSlash(tt.link))
			if err := os.Rename(link, filepath.Join(filepath.Dir(link), tt.to)); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(tt.to, link); err != nil {
				t.Skipf("no symlinks here: %v", err)
			}
			_, _, err := Load(r, "shape scan")
			wantCode(t, err, scaffold.CodeUnsafePath)
			if !strings.Contains(err.Error(), tt.link+" is a symlink; lds shape scan") {
				t.Fatalf("err = %v, want the symlink named", err)
			}
		})
	}
}
