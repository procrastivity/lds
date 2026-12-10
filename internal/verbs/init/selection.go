package initverb

import (
	"fmt"
	"strings"

	"github.com/procrastivity/lds/internal/ldserr"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/templates"
)

// CodeSelection is the failure for a malformed, unknown or conflicting
// selection flag.
const CodeSelection = "validation.selection"

// CodeConfigDiffers is the refusal for a flag that disagrees with the
// existing .lds/config.yaml. init never rewrites the config.
const CodeConfigDiffers = "refusal.config-differs"

// Default track roots (init plan, step 5 and item K).
const (
	DefaultEngineering = "engineering"
	DefaultUser        = "docs"
)

// Options are the selection flags of one init run. A Set field records
// that the person gave the flag, so that it is compared with an existing
// config; a flag that is not given takes the config's value.
type Options struct {
	// Layers holds the raw --layer values, "<layer>=<template>" or
	// "<layer>=skip", in the order given.
	Layers []string

	Engineering    string
	EngineeringSet bool
	User           string
	UserSet        bool
	NoUserTrack    bool
}

// selection is the parsed flags: the layer values that a flag names, and
// the config that the defaults and the flags give together.
type selection struct {
	// named maps each layer that a --layer flag names to its value: a
	// template name or templates.Skip.
	named map[string]string
	// cfg is the config for a project with no .lds/config.yaml: the
	// defaults (item K) with the flags applied.
	cfg *project.Config
}

func selectionError(format string, args ...any) error {
	return ldserr.New(CodeSelection, fmt.Sprintf(format, args...))
}

// parseSelection checks the flags and builds the selection. Every problem
// is a CodeSelection failure. The track paths follow the config loader's
// rules (project.CheckPath, project.Overlaps).
func parseSelection(opts Options) (*selection, error) {
	named := map[string]string{}
	for _, raw := range opts.Layers {
		layer, value, ok := strings.Cut(raw, "=")
		if !ok || layer == "" || value == "" {
			return nil, selectionError("--layer %q: want <layer>=<template> or <layer>=skip", raw)
		}
		if !isLayer(layer) {
			return nil, selectionError("--layer %q: unknown layer %q; layers: %s", raw, layer, strings.Join(project.LayerNames, ", "))
		}
		if value != templates.Skip && !templates.Known(layer, value) {
			return nil, selectionError("--layer %q: %q is not a template for layer %s; choose one of: %s, or skip", raw, value, layer, strings.Join(templates.Options(layer), ", "))
		}
		if prev, dup := named[layer]; dup && prev != value {
			return nil, selectionError("--layer gives layer %s twice, as %q and as %q", layer, prev, value)
		}
		named[layer] = value
	}

	if opts.NoUserTrack && opts.UserSet {
		return nil, selectionError("--user and --no-user-track do not go together")
	}
	eng := DefaultEngineering
	if opts.EngineeringSet {
		eng = opts.Engineering
	}
	user := DefaultUser
	if opts.UserSet {
		user = opts.User
	}
	if opts.NoUserTrack {
		user = ""
	}
	if err := project.CheckPath("--engineering", eng); err != nil {
		return nil, selectionError("%v", err)
	}
	if user != "" {
		if err := project.CheckPath("--user", user); err != nil {
			return nil, selectionError("%v", err)
		}
		if project.Overlaps(eng, user) {
			return nil, selectionError("the engineering track %q and the user track %q must not overlap", eng, user)
		}
	}

	cfg := &project.Config{
		Version: project.ConfigVersion,
		Tracks:  project.Tracks{Engineering: eng, User: user},
		Thresholds: project.Thresholds{
			CodeBlockLines: project.DefaultCodeBlockLines,
			TableRows:      project.DefaultTableRows,
			ListItems:      project.DefaultListItems,
		},
	}
	for _, name := range project.LayerNames {
		value, ok := named[name]
		if !ok {
			def, skip := templates.Default(name)
			value = def
			if skip {
				value = templates.Skip
			}
		}
		l := project.Layer{Name: name}
		if value == templates.Skip {
			l.Skip = true
		} else {
			l.Template = value
		}
		cfg.Layers = append(cfg.Layers, l)
	}
	return &selection{named: named, cfg: cfg}, nil
}

func isLayer(name string) bool {
	for _, n := range project.LayerNames {
		if n == name {
			return true
		}
	}
	return false
}

// layerValue is a layer's selection as a flag writes it: the template, or
// skip.
func layerValue(l project.Layer) string {
	if l.Skip {
		return templates.Skip
	}
	return l.Template
}

// compare checks each key that a flag names against the existing config,
// read from file. A difference is a CodeConfigDiffers refusal that names
// the key, both values and the file. Keys that no flag names take the
// config's values, so they never differ.
func compare(cfg *project.Config, file string, opts Options, sel *selection) error {
	differs := func(key, have, flag, want string) error {
		return ldserr.New(CodeConfigDiffers, fmt.Sprintf(
			"%s: %s is %s, but %s gives %s; lds init never changes the config: edit the file, or drop the flag",
			file, key, have, flag, want))
	}
	if opts.EngineeringSet && cfg.Tracks.Engineering != opts.Engineering {
		return differs("tracks.engineering", fmt.Sprintf("%q", cfg.Tracks.Engineering), "--engineering", fmt.Sprintf("%q", opts.Engineering))
	}
	configUser := "not set"
	if cfg.Tracks.User != "" {
		configUser = fmt.Sprintf("%q", cfg.Tracks.User)
	}
	if opts.UserSet && cfg.Tracks.User != opts.User {
		return differs("tracks.user", configUser, "--user", fmt.Sprintf("%q", opts.User))
	}
	if opts.NoUserTrack && cfg.Tracks.User != "" {
		return differs("tracks.user", configUser, "--no-user-track", "no user track")
	}
	for _, l := range cfg.Layers {
		want, ok := sel.named[l.Name]
		if !ok {
			continue
		}
		if have := layerValue(l); have != want {
			return differs("layers."+l.Name, fmt.Sprintf("%q", have), "--layer", fmt.Sprintf("%q", want))
		}
	}
	return nil
}
