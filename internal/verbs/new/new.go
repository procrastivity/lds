// Package newverb implements `lds new <kind> <title>`: it renders one page
// from its kind's template, writes it where the kind puts it, and records
// it in .lds/manifest.yaml. It never changes a page that exists. It adds
// the page to its folder's README index when that README still matches
// its manifest entry (new plan, item F).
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

lds new never changes a page that exists (refusal.page-exists). It does
not follow a symlink on a path that it writes (refusal.unsafe-path).

lds new adds the page to its folder's README index: the layer folder's
README for a layer kind, and the user track root README for a user kind.
It does this only when the README still matches its manifest entry, and
it renders the README with the template version that the entry records,
so a template change never reaches the README through lds new. When the
README differs from its entry, has no entry, has a template version that
lds cannot get, or does not exist, lds new keeps it as is and writes a
warning on stderr: link the page by hand, or run lds init to create a
missing README. The run still exits 0. The root README is in no index.

The run prints "created <path>", and "updated <readme>" when it updated
the README index. With --json, stdout is one JSON value: the root, the
kind, the template and its source, the created page with its sha256, the
README (its path, its status: updated, current, kept-modified,
kept-unmanaged, kept-base-unknown, missing or none, and a warning when it
was kept or is missing), and the manifest status (created or updated).`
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
  lds new readme "My project"`,
		Args: args,
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cliflags.FromContext(cmd.Context())
			opts.Kind, opts.Title = args[0], args[len(args)-1]
			opts.TemplateSet = cmd.Flags().Changed("template")
			opts.SlugSet = cmd.Flags().Changed("slug")
			opts.DateSet = cmd.Flags().Changed("date")

			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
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

// args accepts <kind> <title>. It also accepts the three arguments of
// `lds new appendix <page> <title>`, so that Run refuses that kind with
// validation.kind, not a usage error: the appendix kind comes later (new
// plan, step 7).
func args(cmd *cobra.Command, args []string) error {
	if len(args) == 3 && args[0] == appendixKind {
		return nil
	}
	return cobra.ExactArgs(2)(cmd, args)
}

// WriteText writes the "created <path>" line, and an "updated <readme>"
// line when the run updated the README index.
func WriteText(w io.Writer, res *Result) error {
	if _, err := fmt.Fprintf(w, "created %s\n", res.Created.Path); err != nil {
		return err
	}
	if res.Readme.Status != ReadmeUpdated {
		return nil
	}
	_, err := fmt.Fprintf(w, "updated %s\n", res.Readme.Path)
	return err
}

// WriteWarning writes the README warning, when there is one, as one
// "lds: new: <warning>" line.
func WriteWarning(w io.Writer, res *Result) error {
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
