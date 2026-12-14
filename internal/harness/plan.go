package harness

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/manifest"
)

// Ownership declares whether a component owns an exclusive tree or only
// enumerated complete files in a shared directory.
type Ownership string

const (
	// Tree includes every member below Root; unexpected files are drift.
	Tree Ownership = "tree"
	// Files excludes neighbors, even when they change during installation.
	Files Ownership = "files"
)

// Component is a resolved ownership boundary. Allowed lists every supported
// current and historical path for Files. Keep retired components with empty
// Output until their old receipts no longer need to be supported. A nil Output
// means inspection for uninstall, not an empty desired projection.
type Component struct {
	ID      string
	Kind    Ownership
	Root    string
	Allowed []string
	Output  map[string][]byte
}

// Receipt is independent of the public command manifest and legacy tree stamp.
// Paths are evidence only: every read is checked against compiled Components.
type Receipt struct {
	Format     int                `json:"format"`
	Tool       string             `json:"tool"`
	Target     string             `json:"target"`
	Version    string             `json:"toolVersion"`
	Components []ReceiptComponent `json:"components"`
}

// ReceiptComponent records one component's resolved binding and member hashes.
type ReceiptComponent struct {
	ID    string            `json:"id"`
	Kind  Ownership         `json:"kind"`
	Root  string            `json:"root"`
	Files map[string]string `json:"files"`
}

// Finding is a flat doctor diagnostic. Comparison names distinguish disk from
// desired drift, including when both comparisons fail for the same path.
type Finding struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ComponentState exposes each component independently of summary precedence.
type ComponentState struct {
	ID    string `json:"id"`
	Root  string `json:"root"`
	State State  `json:"state"`
}

// Inspection is a complete target observation; Pending requires an explicit
// recovery operation even when the ordinary content state is current.
type Inspection struct {
	State      State            `json:"state"`
	Components []ComponentState `json:"components"`
	Findings   []Finding        `json:"findings"`
	Pending    bool             `json:"pending"`
}

// Target is a validated plan plus its private bookkeeping location. Construct
// it with NewTarget; the static registry supplies name, never a CLI path.
type Target struct {
	Name       string
	Components []Component
	Dir        string
}

// NewTarget resolves private XDG state and rejects ambiguous destinations
// before inspection or mutation. It performs no writes.
func NewTarget(name string, components []Component) (*Target, error) {
	if !memberPath(name) || strings.Contains(name, "/") || len(components) == 0 {
		return nil, scopeError(name, "invalid target name or empty plan")
	}
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		state = filepath.Join(home, ".local", "state")
	}
	if !filepath.IsAbs(state) {
		return nil, scopeError(state, "XDG_STATE_HOME must be absolute")
	}
	t := &Target{Name: name, Components: components, Dir: filepath.Join(state, "lds", "install", name)}
	ids := map[string]bool{}
	var destinations []string
	for _, c := range components {
		if !memberPath(c.ID) || strings.Contains(c.ID, "/") || ids[c.ID] || (c.Kind != Tree && c.Kind != Files) || !filepath.IsAbs(c.Root) || filepath.Clean(c.Root) != c.Root || c.Root == string(filepath.Separator) {
			return nil, scopeError(c.Root, "invalid component ID, kind or root")
		}
		ids[c.ID] = true
		for _, p := range c.Allowed {
			if !memberPath(p) {
				return nil, scopeError(p, "invalid allowed path")
			}
		}
		for p := range c.Output {
			if !allowed(c, p) {
				return nil, scopeError(p, "output outside declared scope")
			}
			for other := range c.Output {
				if other != p && containsPath(p, other) {
					return nil, scopeError(p, "overlapping output members: "+other)
				}
			}
		}
		if c.Kind == Tree {
			destinations = append(destinations, c.Root)
		} else {
			for _, p := range c.Allowed {
				destinations = append(destinations, filepath.Join(c.Root, filepath.FromSlash(p)))
			}
		}
	}
	for i, a := range destinations {
		if containsPath(a, t.Dir) || containsPath(t.Dir, a) {
			return nil, scopeError(a, "component overlaps private bookkeeping")
		}
		for _, b := range destinations[:i] {
			if containsPath(a, b) || containsPath(b, a) {
				return nil, scopeError(a, "duplicate or overlapping destinations: "+b)
			}
		}
	}
	return t, nil
}

func memberPath(p string) bool {
	return fs.ValidPath(p) && p != "." && !strings.Contains(p, "\\") && !strings.Contains(p, ":")
}

func allowed(c Component, p string) bool {
	return memberPath(p) && (c.Kind == Tree || slices.Contains(c.Allowed, p))
}

func containsPath(root, p string) bool {
	return root == p || strings.HasPrefix(p, root+string(filepath.Separator))
}

func scopeError(path, reason string) error {
	return ldserr.New("refusal.path-scope-conflict", fmt.Sprintf("path-scope conflict at %q: %s", path, reason))
}

// safePath checks only this destination and its ancestors, never neighboring
// files. Recheck immediately before each mutation; this is not protection
// against an adversarial process swapping ancestors between syscalls.
func safePath(p string) error {
	for current := p; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err == nil && (info.Mode()&os.ModeSymlink != 0 || (current != p && !info.IsDir())) {
			return scopeError(current, "symlink or non-directory ancestor")
		}
		if filepath.Dir(current) == current {
			return nil
		}
	}
}

func fileSum(p string) (string, error) {
	if err := safePath(p); err != nil {
		return "", err
	}
	info, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", scopeError(p, "destination is not a regular file")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	return manifest.Checksum(b), nil
}

func (t *Target) desired(version string) Receipt {
	r := Receipt{Format: 1, Tool: "lds", Target: t.Name, Version: version}
	for _, c := range t.Components {
		r.Components = append(r.Components, ReceiptComponent{ID: c.ID, Kind: c.Kind, Root: c.Root, Files: manifest.ChecksumFiles(c.Output)})
	}
	return r
}

func (t *Target) validateReceipt(r Receipt) error {
	return t.joinProblems(t.receiptProblems(r))
}

// validateEvidence is validateReceipt plus the disk check of evidenceProblems.
func (t *Target) validateEvidence(r Receipt) error {
	return t.joinProblems(t.evidenceProblems(r))
}

func (t *Target) joinProblems(problems map[string]error, err error) error {
	for _, c := range t.Components {
		err = errors.Join(err, problems[c.ID])
	}
	return err
}

// receiptProblems separates globally unusable evidence from independently
// invalid components. Doctor can inspect valid siblings, but mutation still
// requires the entire receipt to validate. A nil map means no component's
// receipt can be trusted, even if JSON decoding populated some fields.
// A compiled component absent from the receipt is not a structural problem;
// evidenceProblems decides whether disk contradicts it (T45).
func (t *Target) receiptProblems(r Receipt) (map[string]error, error) {
	if r.Format != 1 || r.Tool != "lds" || r.Target != t.Name {
		return nil, errors.New("unsupported receipt format or owner")
	}
	problems := map[string]error{}
	var err error
	for _, rc := range r.Components {
		if _, ok := t.component(rc.ID); !ok {
			err = errors.Join(err, scopeError(rc.ID, "unknown receipt component"))
		}
	}
	for _, c := range t.Components {
		var rc ReceiptComponent
		count := 0
		for _, candidate := range r.Components {
			if candidate.ID == c.ID {
				rc = candidate
				count++
			}
		}
		switch {
		case count > 1:
			problems[c.ID] = scopeError(c.Root, "duplicate receipt component: "+c.ID)
		case count == 0:
			// Absent: it owns nothing, and evidenceProblems checks its destinations.
		case rc.Kind != c.Kind || rc.Root != c.Root || rc.Files == nil:
			problems[c.ID] = scopeError(rc.Root, "receipt component binding differs from compiled plan")
		default:
			for _, p := range slices.Sorted(maps.Keys(rc.Files)) {
				if !allowed(c, p) || !validSum(rc.Files[p]) {
					problems[c.ID] = errors.Join(problems[c.ID], scopeError(p, "receipt member outside declared scope or invalid checksum"))
				}
			}
		}
	}
	return problems, err
}

// evidenceProblems adds the disk check of T45 to receiptProblems. A compiled
// component absent from the receipt owns nothing, like a first install of that
// component, only while none of its destinations hold content. A release that
// adds a component therefore upgrades a receipt that predates it; content
// already there keeps the receipt invalid, as T40 has it. Only the
// pre-mutation snapshot (doctor and prepare) applies this check: an operation
// in progress writes those destinations itself, and its pending record, not
// this check, verifies them.
func (t *Target) evidenceProblems(r Receipt) (map[string]error, error) {
	problems, err := t.receiptProblems(r)
	if problems == nil {
		return nil, err
	}
	for _, c := range t.Components {
		if problems[c.ID] != nil || receiptHas(r, c.ID) {
			continue
		}
		present, perr := presentDestination(c)
		if perr != nil {
			problems[c.ID] = perr
		} else if present != "" {
			problems[c.ID] = scopeError(present, "receipt lacks component with content at its destinations: "+c.ID)
		}
	}
	return problems, err
}

// presentDestination returns a destination of c that holds content, or "" when
// none does: an absent or empty tree root, or no Allowed file-set path. Only
// declared destinations are read, never shared neighbors. An unreadable
// destination is an error, never proof of absence.
func presentDestination(c Component) (string, error) {
	if c.Kind == Tree {
		if err := safePath(c.Root); err != nil {
			return "", err
		}
		info, err := os.Lstat(c.Root)
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return c.Root, nil
		}
		entries, err := os.ReadDir(c.Root)
		if err != nil {
			return "", err
		}
		if len(entries) > 0 {
			return c.Root, nil
		}
		return "", nil
	}
	for _, a := range c.Allowed {
		p := filepath.Join(c.Root, filepath.FromSlash(a))
		if err := safePath(p); err != nil {
			return "", err
		}
		_, err := os.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		return p, nil
	}
	return "", nil
}

func validSum(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, ch := range s {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return false
		}
	}
	return true
}

func (t *Target) component(id string) (Component, bool) {
	for _, c := range t.Components {
		if c.ID == id {
			return c, true
		}
	}
	return Component{}, false
}
