// Package newverb implements `lds new <kind> <title>`: it renders one page
// from its kind's template, writes it where the kind puts it, and records
// it in .lds/manifest.yaml. It never replaces a page that exists. It adds
// the page to its folder's README index when that README still matches
// its manifest entry (new plan, item F).
//
// `lds new appendix <page> <title>` makes an appendix of a layer page, and
// adds a link to it in that page (brief, decision 7). That link is the
// only change that lds new makes in a page that exists.
package newverb

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/procrastivity/lds/internal/cliflags"
	"github.com/procrastivity/lds/internal/iostreams"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/surface"
	"github.com/procrastivity/lds/internal/templates"
)

// kindsHelp lists each kind that `lds new` makes, with its folder, its
// file name and its templates.
func kindsHelp() string {
	var b strings.Builder
	for _, name := range Kinds() {
		k, _ := templates.Kind(name)
		var where string
		switch k.Place {
		case templates.PlaceLayer:
			where = k.Folder + " layer"
		case templates.PlaceUser:
			where = "<user>/" + k.Folder + "/"
		case templates.PlaceRoot:
			where = "project root"
		case templates.PlaceAppendix:
			where = "<layer>/appendices/<page-base>/"
		}
		var file string
		switch k.Naming {
		case templates.NamingNumber:
			file = "NNNN-<slug>" + k.Ext
		case templates.NamingReadme:
			file = "README.md"
		default:
			file = "<slug>" + k.Ext
		}
		tmpls := templates.ForKind(name)
		label := "template"
		if len(tmpls) > 1 {
			label = "templates"
		}
		fmt.Fprintf(&b, "  %-16s %s, %s\n  %-16s %s: %s\n", name, where, file, "", label, strings.Join(tmpls, ", "))
	}
	return b.String()
}

func long() string {
	return `Make a page: render the kind's template with the title, write the page
where the kind puts it, and record it in .lds/manifest.yaml.

The project root is the nearest folder, from the current folder upward,
that holds .lds/. Use --project-root to name the root.

Kinds:

` + kindsHelp() + `
<user> is the user track root (tracks.user in .lds/config.yaml). A layer
kind writes into the layer's folder, also when the config moves it. A
layer kind uses the layer's template from the config; --template selects
another template of the same layer for this page. The other kinds have
one template, and --template does not apply to them. A template in
.lds/assets/templates/ replaces the shipped template.

The title is one line: no control characters, no "{{" and no "<!--". The
slug is the title in lowercase, with each run of other characters than
a-z and 0-9 changed to one "-". When the title gives no slug, or not the
file name that you want, use --slug. A decision gets the next ADR
number: the highest NNNN- prefix in the decisions folder, plus one. lds
new never fills a gap in the numbers. The date is today, in local time,
or --date.

lds new never replaces a page that exists (refusal.page-exists). It does
not follow a symlink on a path that it reads or writes
(refusal.unsafe-path).

lds new adds the page to its folder's README index: the layer folder's
README for a layer kind, and both the type folder README and the user
track root README for a user kind. The root keeps its direct page links
and links the populated type folder too. When the type folder has no
README, lds new creates it with the first page.
It does this only when the README still matches its manifest entry, and
it renders the README with the template version that the entry records,
so a template change never reaches the README through lds new. When the
README differs from its entry, has no entry, has a template version that
lds cannot get, or does not exist, lds new keeps it as is and writes a
warning on stderr: link the page by hand, or run lds init to create a
missing README. The run still exits 0. The root README is in no index.

lds new appendix <page> <title> makes an appendix: a page that holds the
long detail of its parent page. <page> is a path, from the current
folder, to the parent page. The appendix goes in
<layer>/appendices/<page-base>/<slug>.md, where <page-base> is the file
name of the parent page without .md. Its "Parent" line links the parent
page. The appendix is in no README index.

The parent page must be a .md file that exists directly in a used
engineering layer folder, also when the config moves the layer. It must
not be a README, an appendix or an ADR: ADRs never take appendices. A
missing page is not-found.page. A page that cannot take an appendix is
refusal.appendix-parent.

Then lds new adds the line "- [<title>](appendices/<page-base>/<slug>.md)"
to the parent page. When the parent page has a "## Appendices" heading,
the line goes after the last list item of that section. When that
section has no list, the line goes after the heading. When the parent
page has no such heading, the line goes in a new "## Appendices" section
at the end of the page. When the title holds "[", "]" or a backslash,
the link text is the file name of the appendix, as in a README index.
lds new does not change other text in the parent page, keeps its file
mode, and does not change its manifest entry.

The run prints "created <path>", and "updated <readme>" when it updated
the README index, or "created <readme>" when it created one. For an appendix, it prints "created <appendix>" and
"updated <parent page>".

With --json, stdout is one JSON value. It holds
the root, the kind, the template and its source, the created page with
its sha256, and the manifest status (created or updated). It also holds
the README: its path, its status (created, updated, current, kept-modified,
kept-unmanaged, kept-base-unknown, missing or none), and a warning when
lds new kept it or it is missing. A user page also has a readmes array
with both index results and their pages. The singular readme still
describes the track root index. For an appendix, it also holds the
parent page: its path, and the status updated.`
}

// Command constructs the `lds new` verb.
func Command(streams *iostreams.Streams) *cobra.Command {
	var opts Options
	cmd := &cobra.Command{
		Use:   "new <kind> <title>",
		Short: "render a page from its kind's template and record it in the manifest",
		Long:  long(),
		Example: `  lds new decision "Use SQLite"
  lds new spec "Login" --template spec-rfc
  lds new guide "Send logs to a file" --slug log-to-file
  lds new readme "My project"
  lds new appendix engineering/reference/cli.md "Error catalog"`,
		Args: args,
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cliflags.FromContext(cmd.Context())
			opts.Kind, opts.Title = args[0], args[len(args)-1]
			if len(args) == 3 {
				opts.Parent = args[1]
			}
			opts.TemplateSet = cmd.Flags().Changed("template")
			opts.SlugSet = cmd.Flags().Changed("slug")
			opts.DateSet = cmd.Flags().Changed("date")

			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			opts.Cwd = cwd
			proj, err := project.Open(cwd, flags.ProjectRoot)
			if err != nil {
				return err
			}
			if flags.Verbose && !flags.JSON {
				if _, err := fmt.Fprintf(streams.Err, "new: project root %s\n", proj.Root); err != nil {
					return err
				}
			}
			res, err := Run(proj, opts)
			if err != nil {
				// C2.2: on failure stdout stays empty. The error message
				// names the page when it was created before the failure.
				return err
			}
			if flags.JSON {
				return WriteJSON(streams.Out, res)
			}
			if err := WriteText(streams.Out, res); err != nil {
				return err
			}
			return WriteWarning(streams.Err, res)
		},
	}
	cmd.Flags().StringVar(&opts.Template, "template", "", "use this template of the kind's layer, not the config's template (layer kinds only)")
	cmd.Flags().StringVar(&opts.Slug, "slug", "", "use this slug in the file name, not the slug of the title: a-z and 0-9 in runs joined by \"-\"")
	cmd.Flags().StringVar(&opts.Date, "date", "", "use this date (YYYY-MM-DD), not today's local date")
	surface.Annotate(cmd, surface.Plumbing)
	return cmd
}

// args accepts <kind> <title>, and appendix <page> <title>.
func args(cmd *cobra.Command, args []string) error {
	if len(args) > 0 && args[0] == appendixKind {
		if len(args) != 3 {
			return fmt.Errorf("kind appendix accepts 3 arg(s): appendix <page> <title>; received %d", len(args))
		}
		return nil
	}
	return cobra.ExactArgs(2)(cmd, args)
}

// WriteText writes the "created <path>" line, and an "updated <readme>"
// or "created <readme>" line when the run updated or created the README
// index, or an "updated <parent>"
// line for an appendix.
func WriteText(w io.Writer, res *Result) error {
	if _, err := fmt.Fprintf(w, "created %s\n", res.Created.Path); err != nil {
		return err
	}
	if res.Parent != nil {
		_, err := fmt.Fprintf(w, "updated %s\n", res.Parent.Path)
		return err
	}
	if len(res.Readmes) > 0 {
		for _, r := range res.Readmes {
			if r.Status == ReadmeUpdated || r.Status == ReadmeCreated {
				if _, err := fmt.Fprintf(w, "%s %s\n", r.Status, r.Path); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if res.Readme.Status == ReadmeUpdated || res.Readme.Status == ReadmeCreated {
		_, err := fmt.Fprintf(w, "%s %s\n", res.Readme.Status, res.Readme.Path)
		return err
	}
	return nil
}

// WriteWarning writes the README warning, when there is one, as one
// "lds: new: <warning>" line.
func WriteWarning(w io.Writer, res *Result) error {
	if len(res.Readmes) > 0 {
		for _, r := range res.Readmes {
			if r.Warning != "" {
				if _, err := fmt.Fprintf(w, "lds: new: %s\n", r.Warning); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if res.Readme.Warning == "" {
		return nil
	}
	_, err := fmt.Fprintf(w, "lds: new: %s\n", res.Readme.Warning)
	return err
}

// WriteJSON writes res as one JSON value.
func WriteJSON(w io.Writer, res *Result) error {
	b, err := json.Marshal(res)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(b))
	return err
}
