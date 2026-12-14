package assetupdate

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/templates"
)

// The operation index is published before payloads. Its completion marker
// distinguishes complete raw recovery from partial or legacy page bundles.
type operation struct {
	Version   int               `yaml:"version"`
	Scope     string            `yaml:"scope"`
	Operation string            `yaml:"operation"`
	Targets   []savedTarget     `yaml:"targets"`
	Files     map[string]string `yaml:"files"`
}

type savedTarget struct {
	Path      string     `yaml:"path"`
	Directory string     `yaml:"directory"`
	Kind      string     `yaml:"kind"`
	Before    savedState `yaml:"before"`
	After     savedState `yaml:"after"`
}

type savedState struct {
	File  snapshot `yaml:"file"`
	Entry snapshot `yaml:"entry"`
}

type snapshot struct {
	Present     bool    `yaml:"present"`
	Snapshot    string  `yaml:"snapshot"`
	SHA256      string  `yaml:"sha256"`
	Permissions *uint32 `yaml:"permissions,omitempty"`
}

type payload struct {
	name string
	data []byte
}

func (s store) retain(r *Result, changes []change) error {
	index := operation{Version: 1, Scope: r.Scope, Operation: "asset-update", Files: map[string]string{}}
	var payloads []payload
	for i, c := range changes {
		if r.Targets[i].Status == "current" {
			continue
		}
		dir := fmt.Sprint(i + 1)
		before, err := (&project.Manifest{Version: 1, Files: []project.Entry{c.before}}).Encode()
		if err != nil {
			return err
		}
		after, err := (&project.Manifest{Version: 1, Files: []project.Entry{c.after}}).Encode()
		if err != nil {
			return err
		}
		for _, p := range []payload{{"base.md", c.base}, {"ours.md", c.ours}, {"theirs.md", c.theirs}, {"before.yaml", before}, {"after.yaml", after}} {
			p.name = path.Join(dir, p.name)
			index.Files[p.name] = templates.Hash(p.data)
			payloads = append(payloads, p)
		}
		ref := func(name string, file bool) snapshot {
			name = path.Join(dir, name)
			x := snapshot{Present: true, Snapshot: name, SHA256: index.Files[name]}
			if file {
				mode := uint32(c.mode)
				x.Permissions = &mode
			}
			return x
		}
		index.Targets = append(index.Targets, savedTarget{
			Path: c.before.Path, Directory: dir, Kind: "export",
			Before: savedState{File: ref("ours.md", true), Entry: ref("before.yaml", false)},
			After:  savedState{File: ref("theirs.md", true), Entry: ref("after.yaml", false)},
		})
	}
	if len(index.Targets) == 0 {
		return nil
	}
	encoded, err := yaml.Marshal(index)
	if err != nil {
		return err
	}
	// Both bases are durable before any replacement. This includes legacy
	// live-base recovery, which cannot be relied on once its export changes.
	for i, c := range changes {
		if r.Targets[i].Status == "current" {
			continue
		}
		for _, raw := range [][]byte{c.base, c.theirs} {
			if err := templates.SaveBase(s.root, s.bases, raw); err != nil {
				return err
			}
			if _, embedded := templates.ByHash(templates.Hash(raw)); !embedded {
				if err := s.syncChain(s.bases); err != nil {
					return err
				}
			}
		}
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return err
	}
	batch := path.Join(s.updates, hex.EncodeToString(id[:]))
	if err := s.root.MkdirAll(batch); err != nil {
		return err
	}
	for i := range r.Targets {
		if r.Targets[i].Status != "current" {
			r.Targets[i].Recovery = filepath.Join(s.root.Path(), filepath.FromSlash(path.Join(batch, fmt.Sprint(i+1))))
		}
	}
	if err := s.root.CreateExclusive(path.Join(batch, "operation.yaml"), encoded); err != nil {
		return err
	}
	if err := s.syncChain(batch); err != nil {
		return err
	}
	for _, p := range payloads {
		if err := s.root.MkdirAll(path.Join(batch, path.Dir(p.name))); err != nil {
			return err
		}
		if err := s.root.CreateExclusive(path.Join(batch, p.name), p.data); err != nil {
			return err
		}
	}
	for _, t := range index.Targets {
		if err := s.syncChain(path.Join(batch, t.Directory)); err != nil {
			return err
		}
	}
	if err := s.root.CreateExclusive(path.Join(batch, "complete"), []byte(templates.Hash(encoded))); err != nil {
		return err
	}
	return s.syncChain(batch)
}

func (s store) syncChain(dir string) error {
	for {
		if err := s.root.SyncDir(dir); err != nil {
			return err
		}
		if dir == "." {
			return nil
		}
		dir = path.Dir(dir)
	}
}
