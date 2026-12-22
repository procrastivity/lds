package templates

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestTemplateUpdateReferenceAuthorityOrder keeps the two migration files
// in the template update reference equal to AuthorityOrder.
func TestTemplateUpdateReferenceAuthorityOrder(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "engineering", "reference", "template-update.md"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range regexp.MustCompile("(?s)```yaml\n(.*?)```").FindAllStringSubmatch(string(data), -1) {
		var doc struct {
			Pages map[string]struct {
				Set map[string]string `yaml:"set"`
			} `yaml:"pages"`
		}
		if err := yaml.Unmarshal([]byte(m[1]), &doc); err != nil {
			t.Fatal(err)
		}
		if v, ok := doc.Pages["engineering/README.md"].Set[VarAuthorityOrder]; ok {
			got = append(got, v)
		}
	}
	const link = "decisions/README.md"
	want := []string{AuthorityOrder(link, false), AuthorityOrder(link, true)}
	if len(got) != len(want) {
		t.Fatalf("the reference has %d authority_order blocks, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("block %d:\n%s\nwant:\n%s", i+1, got[i], want[i])
		}
	}
}
