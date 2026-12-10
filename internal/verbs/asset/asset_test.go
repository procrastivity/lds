package asset

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rootassets "github.com/procrastivity/lds/assets"
	assetchain "github.com/procrastivity/lds/internal/asset"
	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
)

const shipped = "templates/readme-decisions.md"

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func canonical(t *testing.T, path string) string {
	t.Helper()
	got, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// isolate points the user layer at an empty temp dir, so no test reads this
// host's ~/.config/lds, and returns that dir.
func isolate(t *testing.T) string {
	t.Helper()
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	return xdg
}

func codeOf(err error) string {
	var lerr *ldserr.Error
	if errors.As(err, &lerr) {
		return lerr.Code
	}
	return ""
}

func TestResolve(t *testing.T) {
	embedded, err := rootassets.FS.ReadFile(shipped)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		// setup returns the project root ("" for none).
		setup  func(t *testing.T, xdg string) string
		asset  string
		source assetchain.Source
		// file returns the wanted file, given the root and xdg.
		file    func(root, xdg string) string
		content string
		code    string
		msg     string
	}{
		{
			name:    "embedded, no project",
			setup:   func(*testing.T, string) string { return "" },
			asset:   shipped,
			source:  assetchain.SourceEmbedded,
			file:    func(string, string) string { return "" },
			content: string(embedded),
		},
		{
			name:    "project without an override",
			setup:   func(t *testing.T, _ string) string { return t.TempDir() },
			asset:   shipped,
			source:  assetchain.SourceEmbedded,
			file:    func(string, string) string { return "" },
			content: string(embedded),
		},
		{
			name: "project override",
			setup: func(t *testing.T, _ string) string {
				root := canonical(t, t.TempDir())
				write(t, filepath.Join(root, ".lds", "assets", "templates", "readme-decisions.md"), "project copy\n")
				return root
			},
			asset:  shipped,
			source: assetchain.SourceProject,
			file: func(root, _ string) string {
				return filepath.Join(root, ".lds", "assets", "templates", "readme-decisions.md")
			},
			content: "project copy\n",
		},
		{
			name: "user override",
			setup: func(t *testing.T, xdg string) string {
				write(t, filepath.Join(xdg, "lds", "templates", "readme-decisions.md"), "user copy\n")
				return ""
			},
			asset:   shipped,
			source:  assetchain.SourceOverride,
			file:    func(_, xdg string) string { return filepath.Join(xdg, "lds", "templates", "readme-decisions.md") },
			content: "user copy\n",
		},
		{
			name: "project wins over user",
			setup: func(t *testing.T, xdg string) string {
				root := canonical(t, t.TempDir())
				write(t, filepath.Join(xdg, "lds", "templates", "readme-decisions.md"), "user copy\n")
				write(t, filepath.Join(root, ".lds", "assets", "templates", "readme-decisions.md"), "project copy\n")
				return root
			},
			asset:  shipped,
			source: assetchain.SourceProject,
			file: func(root, _ string) string {
				return filepath.Join(root, ".lds", "assets", "templates", "readme-decisions.md")
			},
			content: "project copy\n",
		},
		{
			name: "unknown name, even with a project copy",
			setup: func(t *testing.T, xdg string) string {
				root := t.TempDir()
				write(t, filepath.Join(root, ".lds", "assets", "nope.md"), "project only\n")
				write(t, filepath.Join(xdg, "lds", "nope.md"), "user only\n")
				return root
			},
			asset: "nope.md",
			code:  CodeNotFound,
			msg:   `no shipped asset named "nope.md"`,
		},
		{
			name:  "unknown name, no project",
			setup: func(*testing.T, string) string { return "" },
			asset: "nope.md",
			code:  CodeNotFound,
			msg:   `no shipped asset named "nope.md"`,
		},
		{
			name:  "embed package source is not an asset",
			setup: func(*testing.T, string) string { return "" },
			asset: "assets.go",
			code:  CodeNotFound,
		},
		{
			name:  "parent name",
			setup: func(*testing.T, string) string { return "" },
			asset: "../x",
			code:  CodeUnsafe,
			msg:   `refusing asset "../x": invalid relative name "../x"`,
		},
		{
			name:  "absolute name",
			setup: func(*testing.T, string) string { return "" },
			asset: "/etc/passwd",
			code:  CodeUnsafe,
		},
		{
			name:  "backslash name",
			setup: func(*testing.T, string) string { return "" },
			asset: `templates\readme-decisions.md`,
			code:  CodeUnsafe,
		},
		{
			name:  "unclean name",
			setup: func(*testing.T, string) string { return "" },
			asset: "templates/../templates/readme-decisions.md",
			code:  CodeUnsafe,
		},
		{
			name: "folder at the project path",
			setup: func(t *testing.T, _ string) string {
				root := canonical(t, t.TempDir())
				if err := os.MkdirAll(filepath.Join(root, ".lds", "assets", "templates", "readme-decisions.md"), 0o755); err != nil {
					t.Fatal(err)
				}
				return root
			},
			asset: shipped,
			code:  CodeUnsafe,
			msg:   "is not a regular file",
		},
		{
			name: "symlinked project file",
			setup: func(t *testing.T, _ string) string {
				root := canonical(t, t.TempDir())
				target := filepath.Join(root, "elsewhere.md")
				write(t, target, "elsewhere\n")
				link := filepath.Join(root, ".lds", "assets", "templates", "readme-decisions.md")
				if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, link); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
				return root
			},
			asset: shipped,
			code:  CodeUnsafe,
			msg:   filepath.Join(".lds", "assets", "templates", "readme-decisions.md") + `" is a symlink`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			xdg := isolate(t)
			root := tt.setup(t, xdg)
			got, err := Resolve(root, tt.asset)
			if tt.code != "" {
				if code := codeOf(err); code != tt.code {
					t.Fatalf("Resolve(%q, %q) error = %v (code %q), want code %q", root, tt.asset, err, code, tt.code)
				}
				if !strings.Contains(err.Error(), tt.msg) {
					t.Fatalf("message = %q, want it to contain %q", err.Error(), tt.msg)
				}
				if strings.HasSuffix(err.Error(), "invalid argument") {
					t.Fatalf("message = %q, want no trailing errno text", err.Error())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Source != tt.source || got.Path != tt.file(root, xdg) || string(got.Bytes()) != tt.content {
				t.Fatalf("resolved = (%s, %q, %q), want (%s, %q, %q)", got.Source, got.Path, got.Bytes(), tt.source, tt.file(root, xdg), tt.content)
			}
		})
	}
}

func TestMapError(t *testing.T) {
	permission := &fs.PathError{Op: "open", Path: "/p/.lds/assets/x.md", Err: fs.ErrPermission}
	internal := errors.New("disk on fire")
	tests := []struct {
		name string
		err  error
		code string
		msg  string
	}{
		{"not found", fmt.Errorf("asset: %q is not a known shipped asset: %w", "x.md", fs.ErrNotExist), CodeNotFound, `no shipped asset named "x.md"`},
		{"invalid", fmt.Errorf("asset: project path %q is a symlink: %w", "/p/.lds/assets/x.md", fs.ErrInvalid), CodeUnsafe, `refusing asset "x.md": project path "/p/.lds/assets/x.md" is a symlink`},
		{"permission", fmt.Errorf("asset: reading project asset %q: %w", "/p/.lds/assets/x.md", permission), CodeUnsafe, `refusing asset "x.md": reading project asset "/p/.lds/assets/x.md": open /p/.lds/assets/x.md: permission denied`},
		{"other", internal, "", "disk on fire"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mapError("x.md", tt.err)
			if code := codeOf(got); code != tt.code {
				t.Fatalf("code = %q, want %q", code, tt.code)
			}
			if got.Error() != tt.msg {
				t.Fatalf("message = %q, want %q", got.Error(), tt.msg)
			}
			if tt.code == "" && !errors.Is(got, internal) {
				t.Fatalf("error = %v, want the original error unchanged", got)
			}
		})
	}
}

func TestFindRoot(t *testing.T) {
	proj := canonical(t, t.TempDir())
	if err := os.MkdirAll(filepath.Join(proj, ".lds"), 0o755); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(proj, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	bare := t.TempDir()

	tests := []struct {
		name     string
		cwd      string
		override string
		want     string
		code     string
	}{
		{name: "walk-up finds the root", cwd: sub, want: proj},
		{name: "no project is not a refusal", cwd: bare, want: ""},
		{name: "override names the root", cwd: bare, override: proj, want: proj},
		{name: "override without .lds refuses", cwd: proj, override: bare, code: project.CodeRootNotFound},
		{name: "override that does not exist refuses", cwd: proj, override: filepath.Join(bare, "missing"), code: project.CodeRootNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FindRoot(tt.cwd, tt.override)
			if tt.code != "" {
				if code := codeOf(err); code != tt.code {
					t.Fatalf("FindRoot error = %v (code %q), want code %q", err, code, tt.code)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("FindRoot = (%q, %v), want (%q, nil)", got, err, tt.want)
			}
		})
	}
}

func TestWriteText(t *testing.T) {
	isolate(t)
	embedded, err := Resolve("", shipped)
	if err != nil {
		t.Fatal(err)
	}
	root := canonical(t, t.TempDir())
	file := filepath.Join(root, ".lds", "assets", "templates", "readme-decisions.md")
	write(t, file, "no trailing newline")
	local, err := Resolve(root, shipped)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		r      assetchain.Resolved
		stdout string
		stderr string
	}{
		{"embedded", embedded, string(embedded.Bytes()), "asset: " + shipped + ": embedded\n"},
		{"project", local, "no trailing newline", "asset: " + shipped + ": project " + file + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errw bytes.Buffer
			if err := WriteText(&out, &errw, shipped, tt.r); err != nil {
				t.Fatal(err)
			}
			if out.String() != tt.stdout || errw.String() != tt.stderr {
				t.Fatalf("stdout = %q, stderr = %q; want %q, %q", out.String(), errw.String(), tt.stdout, tt.stderr)
			}
		})
	}
}

func TestWriteJSON(t *testing.T) {
	isolate(t)
	r, err := Resolve("", shipped)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := WriteJSON(&out, shipped, r); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "\n") != 1 || !strings.HasSuffix(out.String(), "\n") {
		t.Fatalf("output = %q, want one line", out.String())
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(r.Bytes())
	want := map[string]any{
		"schemaVersion": float64(1),
		"path":          shipped,
		"source":        "embedded",
		"file":          "",
		"sha256":        hex.EncodeToString(sum[:]),
		"content":       string(r.Bytes()),
	}
	if len(got) != len(want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s = %#v, want %#v", k, got[k], v)
		}
	}
}
