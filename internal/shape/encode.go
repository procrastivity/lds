package shape

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"gopkg.in/yaml.v3"
)

func addRoute(top *yaml.Node) (string, error) {
	var id [32]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", fmt.Errorf("generating the shape route: %w", err)
	}
	route := hex.EncodeToString(id[:])
	pair(top, "route", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Style: yaml.DoubleQuotedStyle, Value: route})
	return route, nil
}

// WithSources returns the manifest data with its sources replaced by
// sources. data is the manifest's current bytes, or nil when there is no
// manifest yet; then the result holds version, sources, and empty entries
// and excluded lists. Only the sources node changes: entries, excluded and
// the comments that yaml.v3 keeps on them stay, though the layout may
// normalize. Sources are sorted by path, each one a flow mapping
// {sha256: "<hex>", lines: N}, with an indent of 2.
//
// WithSources reads its output back and fails when that is not a valid
// manifest with exactly these sources, so data must be a valid manifest.
// Its errors have no verb prefix: the caller adds one.
func WithSources(data []byte, sources map[string]Source) ([]byte, error) {
	node := sourcesNode(sources)
	var doc *yaml.Node
	if data == nil {
		top := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		pair(top, "version", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(Version)})
		pair(top, "sources", node)
		if _, err := addRoute(top); err != nil {
			return nil, err
		}
		pair(top, "entries", &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: yaml.FlowStyle})
		pair(top, "excluded", &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: yaml.FlowStyle})
		doc = &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{top}}
	} else {
		p := parser{file: File}
		var err error
		if doc, err = p.document(data); err != nil {
			return nil, err
		}
		top := doc.Content[0]
		if top.Kind != yaml.MappingNode {
			return nil, p.fail(top, "the top level must be a mapping")
		}
		setSources(top, node)
	}

	out, err := encodeManifest(doc)
	if err != nil {
		return nil, err
	}

	back, err := Parse(File, out)
	if err != nil {
		return nil, fmt.Errorf("the encoded shape manifest does not parse: %w", err)
	}
	if !maps.EqualFunc(back.Sources, sources, func(a, b Source) bool {
		return a.SHA256 == b.SHA256 && a.Lines == b.Lines
	}) {
		return nil, errors.New("the encoded shape manifest does not read back with its sources")
	}
	return out, nil
}

func encodeManifest(doc *yaml.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, fmt.Errorf("encoding the shape manifest: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("encoding the shape manifest: %w", err)
	}
	return buf.Bytes(), nil
}

// sourcesNode builds the sources mapping, sorted by path.
func sourcesNode(sources map[string]Source) *yaml.Node {
	node := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for _, name := range slices.Sorted(maps.Keys(sources)) {
		src := sources[name]
		val := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Style: yaml.FlowStyle}
		pair(val, "sha256", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Style: yaml.DoubleQuotedStyle, Value: src.SHA256})
		pair(val, "lines", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(src.Lines)})
		pair(node, name, val)
	}
	if len(sources) == 0 {
		node.Style = yaml.FlowStyle
	}
	return node
}

// setSources puts node as the value of top's sources key. When top has no
// sources key, it adds one after version, or first when there is no
// version.
func setSources(top, node *yaml.Node) {
	at := 0
	for i := 0; i+1 < len(top.Content); i += 2 {
		switch top.Content[i].Value {
		case "sources":
			top.Content[i+1] = node
			return
		case "version":
			at = i + 2
		}
	}
	key := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "sources"}
	top.Content = slices.Insert(top.Content, at, key, node)
}

func pair(m *yaml.Node, key string, v *yaml.Node) {
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, v)
}

// WithEntries returns the manifest data with entries added at the end of
// its entries list. data must be a valid manifest. The sources, the
// exclusions, the existing entries and their comments stay, though the
// layout may normalize. Each new entry is written with its id, from, to,
// confidence, reason and aliases (title only when set).
//
// WithEntries reads its output back and fails when that does not hold the
// old entries and the new ones.
func WithEntries(data []byte, entries []Entry) ([]byte, error) {
	p := parser{file: File}
	doc, err := p.document(data)
	if err != nil {
		return nil, err
	}
	top := doc.Content[0]
	if top.Kind != yaml.MappingNode {
		return nil, p.fail(top, "the top level must be a mapping")
	}
	var list *yaml.Node
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value == "entries" {
			list = top.Content[i+1]
		}
	}
	if list == nil {
		list = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		pair(top, "entries", list)
	}
	if list.Kind != yaml.SequenceNode {
		return nil, p.fail(list, "entries must be a list")
	}
	before, err := Parse(File, data)
	if err != nil {
		return nil, err
	}
	list.Style = 0
	for _, e := range entries {
		list.Content = append(list.Content, entryNode(e))
	}

	out, err := encodeManifest(doc)
	if err != nil {
		return nil, err
	}
	back, err := Parse(File, out)
	if err != nil {
		return nil, fmt.Errorf("the encoded shape manifest does not parse: %w", err)
	}
	if len(back.Entries) != len(before.Entries)+len(entries) {
		return nil, errors.New("the encoded shape manifest does not read back with its entries")
	}
	return out, nil
}

// spanNode builds the flow mapping of one {file, lines} span.
func spanNode(s Span) *yaml.Node {
	span := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Style: yaml.FlowStyle}
	pair(span, "file", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s.File})
	lines := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s.Lines.String()}
	if s.Lines.Start == s.Lines.End {
		lines = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: s.Lines.String()}
	}
	pair(span, "lines", lines)
	return span
}

// entryNode builds the mapping of one entry.
func entryNode(e Entry) *yaml.Node {
	str := func(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s} }
	n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	pair(n, "id", str(e.ID))
	from := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, s := range e.From {
		from.Content = append(from.Content, spanNode(s))
	}
	pair(n, "from", from)
	if e.Header != nil {
		pair(n, "header", spanNode(*e.Header))
	}
	pair(n, "to", str(e.To))
	if e.Title != "" {
		pair(n, "title", str(e.Title))
	}
	pair(n, "confidence", str(e.Confidence))
	pair(n, "reason", str(e.Reason))
	if len(e.Aliases) > 0 {
		list := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: yaml.FlowStyle}
		for _, a := range e.Aliases {
			list.Content = append(list.Content, str(a))
		}
		pair(n, "aliases", list)
	}
	return n
}
