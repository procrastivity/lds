package templates

import (
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	tests := []struct {
		name     string
		template string
		vars     map[string]string
		want     string
		err      string // a substring of the error, or "" for success
	}{
		{"no placeholders", "# Title\n", nil, "# Title\n", ""},
		{"one", "a {{x}} b\n", map[string]string{"x": "1"}, "a 1 b\n", ""},
		{"repeated", "{{x}}-{{x}}", map[string]string{"x": "y"}, "y-y", ""},
		{"inner spaces", "{{ x }} {{x  }}", map[string]string{"x": "y"}, "y y", ""},
		{"underscore and digits", "{{_a1}} {{getting_started}}", map[string]string{"_a1": "p", "getting_started": "q"}, "p q", ""},
		{"empty value", "[{{x}}]", map[string]string{"x": ""}, "[]", ""},
		{"multi-line value", "{{index}}\n", map[string]string{"index": "- a\n- b"}, "- a\n- b\n", ""},
		{"value is not rescanned", "{{a}}", map[string]string{"a": "{{a}} {{b}}"}, "{{a}} {{b}}", ""},
		{"no escaping", "{{x}}", map[string]string{"x": "<b> & *c* \\n $1"}, "<b> & *c* \\n $1", ""},
		{"not a placeholder", "{x} {{}} {{ }} {{1x}} {{a b}}", nil, "{x} {{}} {{ }} {{1x}} {{a b}}", ""},
		{"adjacent", "{{a}}{{b}}", map[string]string{"a": "1", "b": "2"}, "12", ""},
		{"missing value", "{{a}} {{b}} {{c}}", map[string]string{"b": ""}, "", `no value for placeholder(s) "a", "c"`},
		{"unused var", "{{a}}", map[string]string{"a": "1", "z": "2", "y": "3"}, "", `variable(s) "y", "z" not used`},
		{"unused var, no placeholders", "text", map[string]string{"a": "1"}, "", `variable(s) "a" not used`},
		{"invalid name", "{{a.b}} {{c-d}} {{a.b}}", map[string]string{"a.b": "1"}, "", `invalid placeholder name(s) "a.b", "c-d"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Render([]byte(tt.template), tt.vars)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.err)
				}
				if got != nil {
					t.Fatalf("got %q with an error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			if string(got) != tt.want {
				t.Fatalf("Render = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRender_Deterministic(t *testing.T) {
	tmpl := []byte("{{c}} {{a}} {{b}} {{a}}\n")
	vars := map[string]string{"a": "1", "b": "2", "c": "3"}
	first, err := Render(tmpl, vars)
	if err != nil {
		t.Fatal(err)
	}
	for range 50 {
		got, err := Render(tmpl, vars)
		if err != nil || string(got) != string(first) {
			t.Fatalf("Render = %q, %v; want %q", got, err, first)
		}
	}
}

func TestPlaceholders(t *testing.T) {
	got, err := Placeholders([]byte("{{b}} {{ a }} {{b}} {x}"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "a,b" {
		t.Fatalf("Placeholders = %v", got)
	}
}
