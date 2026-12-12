// Package pathtext finds a file path in a line of text. The survey uses it
// to find the files that cite a Markdown file, and lds shape close uses it
// to find the mentions of a deleted source.
package pathtext

import "bytes"

// Names reports whether line holds the path p as a token: the character
// before it does not continue a longer path, and the character after it
// does not either.
func Names(line []byte, p string) bool {
	needle := []byte(p)
	for from := 0; ; {
		i := bytes.Index(line[from:], needle)
		if i < 0 {
			return false
		}
		i += from
		if StartBoundary(line, i) && EndBoundary(line, i+len(needle)) {
			return true
		}
		from = i + 1
	}
}

// StartBoundary reports whether the text at i starts a path: the
// character before is not a path character, or the two before are "./"
// and that does not follow a path character.
func StartBoundary(line []byte, i int) bool {
	if i == 0 || !PathChar(line[i-1]) {
		return true
	}
	if line[i-1] == '/' && i >= 2 && line[i-2] == '.' {
		return i == 2 || !PathChar(line[i-3])
	}
	return false
}

// EndBoundary reports whether a path ends before j: the next character
// is not a path character. A dot that ends a sentence does not continue
// the path.
func EndBoundary(line []byte, j int) bool {
	if j >= len(line) {
		return true
	}
	if line[j] == '.' {
		return j+1 >= len(line) || !Alnum(line[j+1])
	}
	return !PathChar(line[j])
}

// Alnum reports whether c is an ASCII letter or digit.
func Alnum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// PathChar reports whether c can be part of a path token.
func PathChar(c byte) bool {
	return Alnum(c) || c == '_' || c == '-' || c == '.' || c == '/'
}
