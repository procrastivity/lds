// Package textdiff formats byte-preserving unified diffs for update previews.
package textdiff

import (
	"bytes"
	"fmt"
	"strings"
)

// Unified emits one unified hunk, trimming common outer lines to three lines
// of context. It needs neither an external diff executable nor a quadratic
// line-matching table. Interior unchanged lines remain in the replacement.
func Unified(name string, ours, theirs []byte) string {
	if bytes.Equal(ours, theirs) {
		return ""
	}
	lines := func(b []byte) []string {
		if len(b) == 0 {
			return nil
		}
		list := strings.SplitAfter(string(b), "\n")
		if list[len(list)-1] == "" {
			list = list[:len(list)-1]
		}
		return list
	}
	a, b := lines(ours), lines(theirs)
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	end := 0
	for end < len(a)-start && end < len(b)-start && a[len(a)-1-end] == b[len(b)-1-end] {
		end++
	}
	lo := max(0, start-3)
	tail := min(3, end)
	aEnd, bEnd := len(a)-end, len(b)-end
	var out strings.Builder
	rangeText := func(offset, count int) string {
		if count == 0 {
			return fmt.Sprintf("%d,0", offset)
		}
		return fmt.Sprintf("%d,%d", offset+1, count)
	}
	fmt.Fprintf(&out, "--- %s (current)\n+++ %s (proposed)\n@@ -%s +%s @@\n", name, name,
		rangeText(lo, aEnd+tail-lo), rangeText(lo, bEnd+tail-lo))
	write := func(prefix byte, list []string) {
		for _, line := range list {
			out.WriteByte(prefix)
			out.WriteString(line)
			if !strings.HasSuffix(line, "\n") {
				out.WriteString("\n\\ No newline at end of file\n")
			}
		}
	}
	write(' ', a[lo:start])
	write('-', a[start:aEnd])
	write('+', b[start:bEnd])
	write(' ', a[aEnd:aEnd+tail])
	return out.String()
}
