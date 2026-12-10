package shape

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
)

// SplitLines splits data into lines. A line is the text up to and
// including "\n"; a last line with no "\n" counts too. A "\r" stays part
// of its line. Each line shares data's bytes. Empty data has no lines.
func SplitLines(data []byte) [][]byte {
	var lines [][]byte
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			lines = append(lines, data)
			break
		}
		lines = append(lines, data[:i+1])
		data = data[i+1:]
	}
	return lines
}

// CountLines is the number of lines that SplitLines gives for data.
func CountLines(data []byte) int {
	n := bytes.Count(data, []byte{'\n'})
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	return n
}

// IsBlank reports whether line holds only ASCII whitespace: space, tab,
// "\r", "\n", "\v" or "\f". An empty line is blank.
func IsBlank(line []byte) bool {
	return len(bytes.Trim(line, " \t\r\n\v\f")) == 0
}

// Hash is the lowercase hex sha256 of data, as the manifest records it.
func Hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
