package templates

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var (
	// placeholderPattern matches what `lds check` reports as an unfilled
	// placeholder: {{name}}, with optional spaces inside the braces, and a
	// name that may also hold "." and "-". Render accepts only the names
	// that validName matches, so a template can never leave a placeholder
	// that check would report.
	placeholderPattern = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_.-]*)\s*\}\}`)
	validName          = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// Placeholders returns the variable names that template uses, sorted and
// without repeats. A placeholder with a name that Render does not accept
// (one with "." or "-") is an error.
func Placeholders(template []byte) ([]string, error) {
	var names []string
	var bad []string
	for _, m := range placeholderPattern.FindAllSubmatch(template, -1) {
		name := string(m[1])
		if !validName.MatchString(name) {
			bad = append(bad, name)
			continue
		}
		names = append(names, name)
	}
	if len(bad) > 0 {
		slices.Sort(bad)
		return nil, fmt.Errorf("template: invalid placeholder name(s) %s; a name is letters, digits and _", quoteList(slices.Compact(bad)))
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

// Render replaces each {{name}} placeholder in template with vars[name]
// (init plan item I). It is plain substitution, in one pass over the
// template: a value is inserted as is, with no escaping, and a placeholder
// inside an inserted value is not replaced. Render uses no clock,
// environment or functions, so the same input always gives the same
// output.
//
// Render is strict both ways. A placeholder with no value is an error, and
// so is a value that the template does not use: the recorded vars of a
// rendered file must be exactly the template's variables, so that
// render(template, vars) rebuilds the file and a wrong template-and-vars
// pair is found, not hidden. Use Placeholders to select the vars a
// template takes.
func Render(template []byte, vars map[string]string) ([]byte, error) {
	used, err := Placeholders(template)
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, name := range used {
		if _, ok := vars[name]; !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("template: no value for placeholder(s) %s", quoteList(missing))
	}
	var unused []string
	for name := range vars {
		if _, found := slices.BinarySearch(used, name); !found {
			unused = append(unused, name)
		}
	}
	if len(unused) > 0 {
		slices.Sort(unused)
		return nil, fmt.Errorf("template: variable(s) %s not used by the template", quoteList(unused))
	}
	return placeholderPattern.ReplaceAllFunc(template, func(m []byte) []byte {
		name := placeholderPattern.FindSubmatch(m)[1]
		return []byte(vars[string(name)])
	}), nil
}

func quoteList(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = fmt.Sprintf("%q", n)
	}
	return strings.Join(q, ", ")
}
