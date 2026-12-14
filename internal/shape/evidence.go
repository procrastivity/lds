package shape

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
)

// EvidenceFile belongs to one open shape route, not the template manifest.
const EvidenceFile = Dir + "/extracted.yaml"

// Evidence records the original pages, never the bytes of a reshape.
type Evidence struct {
	Version int                 `yaml:"version"`
	Route   string              `yaml:"route"`
	Targets map[string]Baseline `yaml:"targets"`
}

// Baseline binds the output to its inputs even when two ranges have equal text.
type Baseline struct {
	Mapping string `yaml:"mapping"`
	SHA256  string `yaml:"sha256"`
	Origin  string `yaml:"origin"`
}

// MappingHash omits review fields, positions in the YAML and former IDs.
func (m *Manifest) MappingHash(e Entry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "v1 %q %q\n", e.To, e.Title)
	for _, s := range e.From {
		fmt.Fprintf(&b, "%q %s %s\n", s.File, s.Lines, m.Sources[s.File].SHA256)
	}
	if e.Header != nil {
		h := e.Header
		fmt.Fprintf(&b, "header %q %s %s\n", h.File, h.Lines, m.Sources[h.File].SHA256)
	}
	return Hash([]byte(b.String()))
}

// LoadEvidence leaves Targets nil when no file exists. An unrecognized file
// must never be overwritten by extract or removed by close.
func LoadEvidence(root *safefs.Root, verb, route string) (Evidence, error) {
	present, err := scaffold.Probe(root, verb, EvidenceFile)
	if err != nil || !present {
		return Evidence{Version: 1, Route: route}, err
	}
	p := parser{file: EvidenceFile}
	data, err := root.ReadFile(EvidenceFile, scaffold.MaxStateBytes)
	if err != nil {
		return Evidence{}, p.fail(nil, "%v", err)
	}
	var ev Evidence
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&ev); err != nil {
		return Evidence{}, p.fail(nil, "%v", err)
	}
	if err := dec.Decode(new(yaml.Node)); !errors.Is(err, io.EOF) {
		return Evidence{}, p.fail(nil, "expected one YAML document")
	}
	if ev.Version != 1 || ev.Targets == nil {
		return Evidence{}, p.fail(nil, "expected version 1 and a targets mapping")
	}
	if route == "" || ev.Route != route {
		return Evidence{}, p.fail(nil, "route does not match %s; restore the matching files or move the evidence aside", File)
	}
	for path, b := range ev.Targets {
		if project.CheckPath("target", path) != nil || !sha256Text.MatchString(b.Mapping) || !sha256Text.MatchString(b.SHA256) || (b.Origin != "created" && b.Origin != "verified") {
			return Evidence{}, p.fail(nil, "invalid baseline for %q", path)
		}
	}
	return ev, nil
}

// Upgrade assigns a route before extraction so older binaries refuse to close it.
func Upgrade(root *safefs.Root, verb string) (string, error) {
	data, _, err := Read(root, verb)
	if err != nil {
		return "", err
	}
	p := parser{file: File}
	doc, err := p.document(data)
	if err != nil {
		return "", err
	}
	top := doc.Content[0]
	for i := 0; i < len(top.Content); i += 2 {
		if top.Content[i].Value == "version" {
			top.Content[i+1].Value = "2"
		}
	}
	route, err := addRoute(top)
	if err != nil {
		return "", err
	}
	out, err := encodeManifest(doc)
	if err != nil {
		return "", err
	}
	if _, err := Parse(File, out); err != nil {
		return "", err
	}
	if len(out) > scaffold.MaxStateBytes {
		return "", p.fail(nil, "upgraded manifest exceeds the state size limit")
	}
	if err := root.ReplaceAtomic(File, out); err != nil {
		return "", scaffold.WriteError(verb, File, err)
	}
	return route, nil
}
