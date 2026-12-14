package shape

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
)

var (
	idText     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	sha256Text = regexp.MustCompile(`^[0-9a-f]{64}$`)
	yamlLine   = regexp.MustCompile(`^yaml: line (\d+): (.*)$`)
)

// Parse reads data as a shape manifest. file names the source in every
// failure, which is a CodeManifestInvalid error with the manifest line
// where it can give one.
func Parse(file string, data []byte) (*Manifest, error) {
	p := parser{file: file}
	top, err := p.top(data)
	if err != nil {
		return nil, err
	}
	return p.manifest(top)
}

type parser struct {
	file string
}

func (p parser) fail(n *yaml.Node, format string, args ...any) error {
	msg := fmt.Sprintf(format, args...)
	if n != nil && n.Line > 0 {
		return ldserr.New(CodeManifestInvalid, fmt.Sprintf("%s:%d: %s", p.file, n.Line, msg))
	}
	return ldserr.New(CodeManifestInvalid, fmt.Sprintf("%s: %s", p.file, msg))
}

// top decodes data and returns its top-level mapping node. The document
// node keeps the comments, for encode.
func (p parser) top(data []byte) (*yaml.Node, error) {
	doc, err := p.document(data)
	if err != nil {
		return nil, err
	}
	top := doc.Content[0]
	if top.Kind != yaml.MappingNode {
		return nil, p.fail(top, "the top level must be a mapping")
	}
	return top, nil
}

func (p parser) document(data []byte) (*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, p.fail(nil, "the file is empty; it needs version and sources")
		}
		return nil, p.yamlError(err)
	}
	if len(doc.Content) == 0 {
		return nil, p.fail(nil, "the file is empty; it needs version and sources")
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, p.fail(&extra, "the file holds more than one YAML document")
	}
	return &doc, nil
}

func (p parser) yamlError(err error) error {
	msg := err.Error()
	if m := yamlLine.FindStringSubmatch(msg); m != nil {
		return ldserr.New(CodeManifestInvalid, fmt.Sprintf("%s:%s: not valid YAML: %s", p.file, m[1], m[2]))
	}
	return p.fail(nil, "not valid YAML: %s", strings.TrimPrefix(msg, "yaml: "))
}

func (p parser) manifest(top *yaml.Node) (*Manifest, error) {
	m := &Manifest{Sources: map[string]Source{}}
	err := p.fields(top, "", []string{"version", "sources", "entries", "excluded", "route"}, func(key string, v *yaml.Node) error {
		switch key {
		case "version":
			n, err := p.count(v, "version")
			if err != nil {
				return err
			}
			if n != 1 && n != Version {
				return p.fail(v, "version %d is not supported; this lds reads versions 1 and %d", n, Version)
			}
			m.Version = n
		case "route":
			if v.Kind != yaml.ScalarNode || !sha256Text.MatchString(v.Value) {
				return p.fail(v, "route must be 64 lowercase hex digits")
			}
			m.Route = v.Value
		case "sources":
			return p.sources(v, m.Sources)
		case "entries":
			return p.list(v, "entries", func(i int, n *yaml.Node) error {
				e, err := p.entry(n, fmt.Sprintf("entries[%d]", i))
				if err != nil {
					return err
				}
				m.Entries = append(m.Entries, e)
				return nil
			})
		case "excluded":
			return p.list(v, "excluded", func(i int, n *yaml.Node) error {
				x, err := p.exclusion(n, fmt.Sprintf("excluded[%d]", i))
				if err != nil {
					return err
				}
				m.Excluded = append(m.Excluded, x)
				return nil
			})
		}
		return nil
	}, "version", "sources")
	if err != nil {
		return nil, err
	}
	if (m.Version == Version) != (m.Route != "") {
		return nil, p.fail(top, "version 2 requires a route and version 1 forbids it")
	}
	return m, nil
}

// fields calls fn for each key of the mapping v, in file order. where
// names v in messages ("" is the top level). A key not in known, a key
// given twice, or a key of required that is missing is a failure.
func (p parser) fields(v *yaml.Node, where string, known []string, fn func(key string, val *yaml.Node) error, required ...string) error {
	prefix := ""
	if where != "" {
		prefix = where + "."
		if v.Kind != yaml.MappingNode {
			return p.fail(v, "%s must be a mapping with %s", where, strings.Join(known, ", "))
		}
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(v.Content); i += 2 {
		k, val := v.Content[i], v.Content[i+1]
		if seen[k.Value] {
			return p.fail(k, "duplicate key %s%s", prefix, k.Value)
		}
		seen[k.Value] = true
		if !slices.Contains(known, k.Value) {
			return p.fail(k, "unknown key %s%s; known keys: %s", prefix, k.Value, strings.Join(known, ", "))
		}
		if err := fn(k.Value, val); err != nil {
			return err
		}
	}
	for _, key := range required {
		if !seen[key] {
			return p.fail(v, "missing key %s%s", prefix, key)
		}
	}
	return nil
}

func (p parser) list(v *yaml.Node, name string, fn func(i int, n *yaml.Node) error) error {
	if v.Kind != yaml.SequenceNode {
		return p.fail(v, "%s must be a list", name)
	}
	for i, n := range v.Content {
		if err := fn(i, n); err != nil {
			return err
		}
	}
	return nil
}

func (p parser) sources(v *yaml.Node, out map[string]Source) error {
	if v.Kind != yaml.MappingNode {
		return p.fail(v, "sources must be a mapping from a source path to {sha256, lines}")
	}
	for i := 0; i+1 < len(v.Content); i += 2 {
		k, val := v.Content[i], v.Content[i+1]
		name, err := p.path(k, "a source path")
		if err != nil {
			return err
		}
		if _, dup := out[name]; dup {
			return p.fail(k, "source %q is listed twice", name)
		}
		where := fmt.Sprintf("sources[%q]", name)
		src := Source{Line: k.Line}
		err = p.fields(val, where, []string{"sha256", "lines"}, func(key string, f *yaml.Node) error {
			switch key {
			case "sha256":
				if f.Kind != yaml.ScalarNode || !sha256Text.MatchString(f.Value) {
					return p.fail(f, "%s.sha256 must be 64 lowercase hex digits", where)
				}
				src.SHA256 = f.Value
			case "lines":
				n, err := p.count(f, where+".lines")
				if err != nil {
					return err
				}
				src.Lines = n
			}
			return nil
		}, "sha256", "lines")
		if err != nil {
			return err
		}
		out[name] = src
	}
	return nil
}

func (p parser) entry(v *yaml.Node, where string) (Entry, error) {
	e := Entry{Line: v.Line}
	known := []string{"id", "from", "to", "title", "confidence", "reason", "aliases", "header"}
	err := p.fields(v, where, known, func(key string, f *yaml.Node) error {
		var err error
		switch key {
		case "id":
			e.ID, err = p.id(f, where+".id")
		case "from":
			err = p.from(f, where+".from", &e)
		case "header":
			var s Span
			s, err = p.span(f, where+".header")
			e.Header = &s
		case "to":
			e.To, err = p.str(f, where+".to")
		case "title":
			e.Title, err = p.title(f, where+".title")
		case "confidence":
			e.Confidence, err = p.str(f, where+".confidence")
			if err == nil && !slices.Contains(Confidences, e.Confidence) {
				err = p.fail(f, "%s.confidence %q is not one of %s", where, e.Confidence, strings.Join(Confidences, ", "))
			}
		case "reason":
			e.Reason, err = p.reason(f, where+".reason")
		case "aliases":
			e.Aliases, err = p.aliases(f, where+".aliases")
		}
		return err
	}, "id", "from", "to", "confidence", "reason")
	return e, err
}

func (p parser) from(v *yaml.Node, where string, e *Entry) error {
	if v.Kind != yaml.SequenceNode || len(v.Content) == 0 {
		return p.fail(v, "%s must be a list of at least one {file, lines}", where)
	}
	for i, n := range v.Content {
		s, err := p.span(n, fmt.Sprintf("%s[%d]", where, i))
		if err != nil {
			return err
		}
		e.From = append(e.From, s)
	}
	return nil
}

// span reads one {file, lines} mapping.
func (p parser) span(n *yaml.Node, at string) (Span, error) {
	s := Span{Line: n.Line}
	err := p.fields(n, at, []string{"file", "lines"}, func(key string, f *yaml.Node) error {
		var err error
		switch key {
		case "file":
			s.File, err = p.path(f, at+".file")
		case "lines":
			s.Lines, err = p.lines(f, at+".lines")
		}
		return err
	}, "file", "lines")
	return s, err
}

func (p parser) exclusion(v *yaml.Node, where string) (Exclusion, error) {
	x := Exclusion{Line: v.Line}
	err := p.fields(v, where, []string{"file", "lines", "reason"}, func(key string, f *yaml.Node) error {
		var err error
		switch key {
		case "file":
			x.File, err = p.path(f, where+".file")
		case "lines":
			x.Lines, err = p.lines(f, where+".lines")
		case "reason":
			x.Reason, err = p.reason(f, where+".reason")
		}
		return err
	}, "file", "lines", "reason")
	return x, err
}

// count reads a whole number of 0 or more.
func (p parser) count(v *yaml.Node, name string) (int, error) {
	var n int
	if v.Kind != yaml.ScalarNode || v.Tag != "!!int" || v.Decode(&n) != nil {
		return 0, p.fail(v, "%s must be a whole number", name)
	}
	if n < 0 {
		return 0, p.fail(v, "%s must not be less than 0", name)
	}
	return n, nil
}

func (p parser) str(v *yaml.Node, name string) (string, error) {
	if v.Kind != yaml.ScalarNode || v.Tag != "!!str" {
		return "", p.fail(v, "%s must be a string", name)
	}
	if v.Value == "" {
		return "", p.fail(v, "%s must not be empty", name)
	}
	return v.Value, nil
}

// path reads a source path: a clean relative path below the project root,
// with forward slashes, and not inside .lds/.
func (p parser) path(v *yaml.Node, name string) (string, error) {
	s, err := p.str(v, name)
	if err != nil {
		return "", err
	}
	if err := project.CheckPath(name, s); err != nil {
		return "", p.fail(v, "%s", err.Error())
	}
	return s, nil
}

// id reads an entry id. An id of digits only is a YAML number, so a plain
// scalar of either type is read by its text.
func (p parser) id(v *yaml.Node, name string) (string, error) {
	if v.Kind != yaml.ScalarNode || (v.Tag != "!!str" && v.Tag != "!!int") {
		return "", p.fail(v, "%s must be a string", name)
	}
	if !idText.MatchString(v.Value) {
		return "", p.fail(v, "%s %q must be lowercase letters and digits in words joined by single hyphens, such as one-binary", name, v.Value)
	}
	return v.Value, nil
}

// lines reads a range: "A-B" is a string, and "A" alone is a number.
func (p parser) lines(v *yaml.Node, name string) (Range, error) {
	if v.Kind != yaml.ScalarNode || (v.Tag != "!!str" && v.Tag != "!!int") {
		return Range{}, p.fail(v, "%s must be A-B or A", name)
	}
	r, err := ParseRange(v.Value)
	if err != nil {
		return Range{}, p.fail(v, "%s %v", name, err)
	}
	return r, nil
}

func (p parser) reason(v *yaml.Node, name string) (string, error) {
	s, err := p.str(v, name)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(s) == "" {
		return "", p.fail(v, "%s must not be blank", name)
	}
	return s, nil
}

func (p parser) title(v *yaml.Node, name string) (string, error) {
	s, err := p.str(v, name)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(s) == "" {
		return "", p.fail(v, "%s must not be blank", name)
	}
	if strings.ContainsFunc(s, unicode.IsControl) {
		return "", p.fail(v, "%s must be one line with no control characters", name)
	}
	return s, nil
}

// aliases reads the former IDs of an entry: a list of at least one
// one-line text with no "|" and no backtick, so that it fits a table cell.
// An ID such as 12 is a YAML number, so a plain scalar of either type is
// read by its text.
func (p parser) aliases(v *yaml.Node, name string) ([]string, error) {
	if v.Kind != yaml.SequenceNode || len(v.Content) == 0 {
		return nil, p.fail(v, "%s must be a list of at least one former ID", name)
	}
	out := make([]string, 0, len(v.Content))
	for i, n := range v.Content {
		at := fmt.Sprintf("%s[%d]", name, i)
		if n.Kind != yaml.ScalarNode || (n.Tag != "!!str" && n.Tag != "!!int") {
			return nil, p.fail(n, "%s must be a string", at)
		}
		s := n.Value
		switch {
		case strings.TrimSpace(s) == "":
			return nil, p.fail(n, "%s must not be blank", at)
		case s != strings.TrimSpace(s):
			return nil, p.fail(n, "%s must have no space at its ends", at)
		case strings.ContainsFunc(s, unicode.IsControl) || strings.ContainsAny(s, "|`"):
			return nil, p.fail(n, "%s must be one line with no control character, no | and no backtick", at)
		}
		out = append(out, s)
	}
	return out, nil
}
