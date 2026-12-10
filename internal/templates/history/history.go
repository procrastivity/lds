// Package history embeds the retired versions of lds's templates (init
// plan item H). Each file is named by the sha256 of its bytes, in
// lowercase hex. The files sit in their own embed package, not under
// assets/, so they are not assets and nothing can override them
// (toolsmith C5.4).
//
// The embed directive refuses a pattern that matches no file, and the
// folder has no retired version until a template changes. So the pattern is "*", which
// also matches README.txt and this package's Go source. File ignores every
// name that is not 64 lowercase hex characters.
package history

import (
	"embed"
	"io/fs"
	"regexp"
)

//go:embed *
var files embed.FS

var hashName = regexp.MustCompile(`^[0-9a-f]{64}$`)

// IsHashName reports whether name has the form of a history file name: 64
// lowercase hex characters.
func IsHashName(name string) bool {
	return hashName.MatchString(name)
}

// File returns the retired template version with the given sha256, in
// lowercase hex.
func File(sha string) ([]byte, bool) {
	if !IsHashName(sha) {
		return nil, false
	}
	data, err := files.ReadFile(sha)
	if err != nil {
		return nil, false
	}
	return data, true
}

// Names returns the names of every history file, sorted.
func Names() ([]string, error) {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.Type().IsRegular() && IsHashName(e.Name()) {
			out = append(out, e.Name())
		}
	}
	return out, nil
}
