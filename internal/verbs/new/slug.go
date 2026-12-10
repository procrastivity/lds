package newverb

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/procrastivity/lds/internal/ldserr"
)

// slugPattern is check's ADR slug pattern (new plan, item B): runs of a-z
// and 0-9, joined by one "-".
var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// CheckTitle refuses a title that is not one usable line (new plan, item
// B): an empty or blank title, invalid UTF-8, a control character or a
// line or paragraph separator, space at either end, "{{" (check would
// read it as a placeholder) and "<!--" (it would start a guidance
// comment). It does not trim the title: a title is used as given, or
// refused. Each failure is CodeTitle.
func CheckTitle(title string) error {
	fail := func(why string) error {
		return ldserr.New(CodeTitle, fmt.Sprintf("title %q %s", title, why))
	}
	switch {
	case !utf8.ValidString(title):
		return fail("is not valid UTF-8")
	case strings.TrimSpace(title) == "":
		return fail("is empty; give the page a title")
	case strings.Contains(title, "{{"):
		return fail(`holds "{{", which check reads as a placeholder`)
	case strings.Contains(title, "<!--"):
		return fail(`holds "<!--", which starts a comment`)
	}
	for _, r := range title {
		if unicode.IsControl(r) || r == ' ' || r == ' ' {
			return fail(fmt.Sprintf("holds the control character %U; a title is one line", r))
		}
	}
	first, _ := utf8.DecodeRuneInString(title)
	last, _ := utf8.DecodeLastRuneInString(title)
	if unicode.IsSpace(first) || unicode.IsSpace(last) {
		return fail("starts or ends with space; remove the space")
	}
	return nil
}

// Slug makes the slug of a title (new plan, item B): it lowercases A-Z,
// keeps a-z and 0-9, changes every other run of characters to one "-",
// and trims "-" at both ends. A non-ASCII letter is an other character:
// Slug does not transliterate. The result is "" when the title has no
// a-z, A-Z or 0-9.
func Slug(title string) string {
	var b strings.Builder
	gap := false
	for _, r := range title {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteByte('-')
		}
		gap = false
		b.WriteRune(r)
	}
	return b.String()
}

// ValidSlug reports whether s is a slug: runs of a-z and 0-9, joined by
// one "-".
func ValidSlug(s string) bool {
	return slugPattern.MatchString(s)
}

// pageSlug is --slug, or the slug of the title.
func pageSlug(opts Options) (string, error) {
	if opts.SlugSet {
		if !ValidSlug(opts.Slug) {
			return "", ldserr.New(CodeTitle, fmt.Sprintf("--slug %q is not a slug: use runs of a-z and 0-9, joined by one \"-\"", opts.Slug))
		}
		return opts.Slug, nil
	}
	slug := Slug(opts.Title)
	if slug == "" {
		return "", ldserr.New(CodeTitle, fmt.Sprintf("title %q gives an empty slug: it has no a-z, A-Z or 0-9; pass --slug", opts.Title))
	}
	return slug, nil
}
