package shape

import (
	"reflect"
	"testing"
)

func TestSplitLines(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"empty", "", nil},
		{"one line, no newline", "a", []string{"a"}},
		{"one line", "a\n", []string{"a\n"}},
		{"a blank last line", "a\n\n", []string{"a\n", "\n"}},
		{"only a newline", "\n", []string{"\n"}},
		{"no newline at the end", "a\nb", []string{"a\n", "b"}},
		{"CRLF", "a\r\nb\r\n", []string{"a\r\n", "b\r\n"}},
		{"CRLF, no newline at the end", "a\r\nb\r", []string{"a\r\n", "b\r"}},
		{"a lone CR is not a line end", "a\rb\n", []string{"a\rb\n"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, l := range SplitLines([]byte(tt.in)) {
				got = append(got, string(l))
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("SplitLines(%q) = %q, want %q", tt.in, got, tt.want)
			}
			if n := CountLines([]byte(tt.in)); n != len(tt.want) {
				t.Fatalf("CountLines(%q) = %d, want %d", tt.in, n, len(tt.want))
			}
		})
	}
}

func TestIsBlank(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"", true},
		{"\n", true},
		{"\r\n", true},
		{"\r", true},
		{"  \t \n", true},
		{"\v\f\n", true},
		{"a\n", false},
		{"  a  \r\n", false},
		{" \n", false},
		{"#\n", false},
	}
	for _, tt := range tests {
		if got := IsBlank([]byte(tt.in)); got != tt.want {
			t.Errorf("IsBlank(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestHash(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{"abc", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
		// Raw bytes: CRLF hashes differently from LF.
		{"a\n", "87428fc522803d31065e7bce3cf03fe475096631e5e07bbd7a0fde60c4cf25c7"},
		{"a\r\n", "8e4621379786ef42a4fec155cd525c291dd7db3c1fde3478522f4f61c03fd1bd"},
	}
	for _, tt := range tests {
		if got := Hash([]byte(tt.in)); got != tt.want {
			t.Errorf("Hash(%q) = %s, want %s", tt.in, got, tt.want)
		}
	}
}
