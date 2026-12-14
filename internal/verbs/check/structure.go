package check

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/procrastivity/lds/internal/markdown"
	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/survey"
	"github.com/procrastivity/lds/internal/templates"
)

// Finding codes for the layer structure.
const (
	codeLayoutUnknownFolder   = "layout.unknown-folder"
	codeLayoutSkippedLayer    = "layout.skipped-layer"
	codeLayoutUserUnsorted    = "layout.user-unsorted"
	codeADRBadName            = "adr.bad-name"
	codeADRDuplicateNumber    = "adr.duplicate-number"
	codeADRNumberGap          = "adr.number-gap"
	codeADRStatusMissing      = "adr.status-missing"
	codeADRStatusUnknown      = "adr.status-unknown"
	codeADRAppendix           = "adr.appendix"
	codeAppendixParentMissing = "appendix.parent-missing"
	codeAppendixUnlinked      = "appendix.unlinked"
	codeIndexPageUnlinked     = "index.page-unlinked"
	codeIndexFolderUnlinked   = "index.folder-unlinked"
	codeIndexReadmeMissing    = "index.readme-missing"
	codeMaintenanceCopy       = "maintenance.copy"
)

// skipStructureUnread marks a README or appendix parent that check could
// not read, so it cannot tell which pages the file links.
const skipStructureUnread = "structure.unread"

const (
	readmeName      = "README.md"
	appendicesName  = "appendices"
	maintenanceName = "maintenance"
)

// maintenanceCopies are the lds-old workflow files that the projected lds
// skill replaces (brief, decision 6).
var maintenanceCopies = []string{"audit", "refine", "sync", "update"}

var (
	// adrStatus matches the status line: "**Status**: x" or "**Status:** x",
	// with the key in any case, optionally as a list item.
	adrStatus = regexp.MustCompile(`(?i)^\s{0,3}(?:[-+*][ \t]+)?\*\*status(?:\*\*:|:\*\*)[ \t]*(.*)$`)
	// adrStatusValue is the accepted status set. "superseded by" needs a
	// Markdown link (inline or reference) to the superseding ADR.
	adrStatusValue = regexp.MustCompile(`(?i)^(?:(?:proposed|accepted|rejected|deprecated)\s*$|superseded by\s+\[[^\]\n]+\](?:\([^)\n]*\)|\[[^\]\n]*\]))`)
)

// entry is one folder entry, classified without following symlinks.
type entry struct {
	name    string
	dir     bool
	page    bool // a regular .md file
	feature bool // a regular .feature file
}

// listDir lists rel without following symlinks. It drops hidden entries
// and symlinks (the page scan records symlinks as skips). ok is false when
// rel does not exist, is a symlink, or is not a folder.
func listDir(t *safefs.Root, rel string) (entries []entry, ok bool, err error) {
	info, err := t.Stat(rel)
	switch {
	case isNotExist(err), errors.Is(err, safefs.ErrSymlink):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case !info.IsDir():
		return nil, false, nil
	}
	des, err := t.ReadDir(rel)
	if err != nil {
		return nil, false, err
	}
	for _, de := range des {
		name := de.Name()
		if strings.HasPrefix(name, ".") || de.Type()&fs.ModeSymlink != 0 {
			continue
		}
		e := entry{name: name, dir: de.IsDir()}
		e.page = de.Type().IsRegular() && isMarkdown(name)
		e.feature = de.Type().IsRegular() && isFeature(name)
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })
	return entries, true, nil
}

// checkStructure checks the layer structure: the folders under the
// engineering root, skipped layers, ADR names and statuses, appendices,
// folder indexes and old maintenance copies.
func checkStructure(r *Report, ps *pageSet, cfg *project.Config) error {
	steps := []func(*Report, *pageSet, *project.Config) error{
		checkLayout,
		checkSkippedLayers,
		checkUserUnsorted,
		checkADRs,
		checkAppendices,
		checkIndexes,
		checkMaintenance,
	}
	for _, step := range steps {
		if err := step(r, ps, cfg); err != nil {
			return err
		}
	}
	return nil
}

// checkLayout reports each folder directly under the engineering root that
// is not a layer folder, and each page there other than README.md. The
// maintenance/ folder is left to checkMaintenance. The other/ folder is
// the fallback folder of ADR-0007, so it is a known folder.
func checkLayout(r *Report, ps *pageSet, cfg *project.Config) error {
	eng := cfg.Tracks.Engineering
	entries, ok, err := listDir(ps.root, eng)
	if err != nil || !ok {
		return err
	}
	layerDirs := map[string]bool{}
	for _, l := range cfg.Layers {
		layerDirs[cfg.LayerDir(l)] = true
	}
	for _, e := range entries {
		rel := path.Join(eng, e.name)
		switch {
		case e.dir && !layerDirs[rel] && e.name != maintenanceName && e.name != project.OtherName:
			// A folder with no file is a leftover, such as the folder that
			// lds shape close empties. Git does not track it.
			if has, err := holdsFiles(ps.root, rel); err != nil {
				return err
			} else if !has {
				continue
			}
			r.Add(Finding{
				Code: codeLayoutUnknownFolder, Severity: Error, Path: rel,
				Message: fmt.Sprintf("folder %s is not a layer folder; layers: %s", rel, strings.Join(project.LayerNames, ", ")),
			})
		case e.page && e.name != readmeName:
			r.Add(Finding{
				Code: codeLayoutUnknownFolder, Severity: Error, Path: rel,
				Message: "page in the engineering root; move it into a layer folder",
			})
		}
	}
	return nil
}

// holdsFiles reports whether the folder rel, or a folder below it, holds a
// file of any kind. A symlink counts as a file.
func holdsFiles(t *safefs.Root, rel string) (bool, error) {
	des, err := t.ReadDir(rel)
	switch {
	case isNotExist(err), errors.Is(err, safefs.ErrSymlink):
		return true, nil
	case err != nil:
		return false, err
	}
	for _, de := range des {
		if !de.IsDir() {
			return true, nil
		}
		if has, err := holdsFiles(t, path.Join(rel, de.Name())); err != nil || has {
			return has, err
		}
	}
	return false, nil
}

// checkUserUnsorted advises when the user track root holds Markdown
// outside its type folders and other/. The survey spec and ADR-0007 give
// "a warning", so the finding is advisory. It names lds survey as the next
// step. A Markdown file directly in the root that the root README does not
// link gets index.page-unlinked instead, whose message names lds survey
// too, so that the two findings do not give opposite advice.
func checkUserUnsorted(r *Report, ps *pageSet, cfg *project.Config) error {
	for _, s := range scaffold.Strays(ps.root, cfg) {
		if s.File {
			unlinked, err := unlinkedInRoot(ps, cfg, s.Path)
			if err != nil {
				return err
			}
			if unlinked {
				continue // the index rule reports it, with the same advice
			}
		}
		r.Add(Finding{Code: codeLayoutUserUnsorted, Severity: Advisory, Path: s.Path, Message: s.Message()})
	}
	return nil
}

// unlinkedInRoot reports whether index.page-unlinked fires for the page
// rel, directly in the user track root: the root README exists, and it
// does not link the page.
func unlinkedInRoot(ps *pageSet, cfg *project.Config, rel string) (bool, error) {
	readme := path.Join(cfg.Tracks.User, readmeName)
	if !slices.Contains(ps.scanned, readme) {
		return false, nil
	}
	p, err := ps.get(readme)
	if err != nil || p.parsed == nil {
		return false, err
	}
	return !linkedPaths(readme, p.parsed)[rel], nil
}

// checkSkippedLayers reports the folder of a layer that the config sets to
// skip.
func checkSkippedLayers(r *Report, ps *pageSet, cfg *project.Config) error {
	for _, l := range cfg.Layers {
		if !l.Skip {
			continue
		}
		dir := cfg.LayerDir(l)
		if _, ok, err := listDir(ps.root, dir); err != nil {
			return err
		} else if ok {
			r.Add(Finding{
				Code: codeLayoutSkippedLayer, Severity: Advisory, Path: dir,
				Message: fmt.Sprintf("folder for layer %s, which .lds/config.yaml sets to skip", l.Name),
			})
		}
	}
	return nil
}

// checkADRs checks the pages directly in the decisions layer folder: the
// NNNN-kebab-title.md name, unique and contiguous numbers, and the
// **Status**: line. ADRs never take appendices (brief, decision 7).
func checkADRs(r *Report, ps *pageSet, cfg *project.Config) error {
	l, ok := cfg.Layer("decisions")
	if !ok || l.Skip {
		return nil
	}
	dir := cfg.LayerDir(l)
	entries, ok, err := listDir(ps.root, dir)
	if err != nil || !ok {
		return err
	}

	type adr struct {
		path   string
		number int
	}
	var adrs []adr
	for _, e := range entries {
		rel := path.Join(dir, e.name)
		if e.dir && e.name == appendicesName {
			r.Add(Finding{
				Code: codeADRAppendix, Severity: Error, Path: rel,
				Message: "ADRs never take appendices; move the material into the ADR or another layer",
			})
			continue
		}
		if !e.page || e.name == readmeName {
			continue
		}
		if err := checkADRStatus(r, ps, rel); err != nil {
			return err
		}
		m := project.ADRName.FindStringSubmatch(e.name)
		if m == nil {
			r.Add(Finding{
				Code: codeADRBadName, Severity: Error, Path: rel,
				Message: fmt.Sprintf("ADR file name %q is not NNNN-kebab-title.md", e.name),
			})
			continue
		}
		n, _ := strconv.Atoi(m[1])
		adrs = append(adrs, adr{path: rel, number: n})
	}
	if len(adrs) == 0 {
		return nil
	}

	// Entries are sorted by name, so the first file for a number is the
	// first in name order, and numbers ascend.
	first := map[int]string{}
	for _, a := range adrs {
		if prev, dup := first[a.number]; dup {
			r.Add(Finding{
				Code: codeADRDuplicateNumber, Severity: Error, Path: a.path,
				Message: fmt.Sprintf("ADR number %04d is also used by %s", a.number, prev),
			})
			continue
		}
		first[a.number] = a.path
	}
	next := min(1, adrs[0].number)
	for _, a := range adrs {
		for ; next < a.number; next++ {
			r.Add(Finding{
				Code: codeADRNumberGap, Severity: Advisory, Path: a.path,
				Message: fmt.Sprintf("ADR number %04d is missing before this ADR", next),
			})
		}
		if a.number >= next {
			next = a.number + 1
		}
	}
	return nil
}

// checkADRStatus checks the first **Status**: line outside code.
func checkADRStatus(r *Report, ps *pageSet, rel string) error {
	p, err := ps.get(rel)
	if err != nil {
		return err
	}
	if p.parsed == nil {
		return nil // the page scan already recorded the skip
	}
	for i, line := range p.parsed.Prose {
		m := adrStatus.FindStringSubmatch(markdown.StripQuote(line))
		if m == nil {
			continue
		}
		value := strings.TrimSpace(m[1])
		if !adrStatusValue.MatchString(value) {
			r.Add(Finding{
				Code: codeADRStatusUnknown, Severity: Error, Path: rel, Line: i + 1,
				Message: fmt.Sprintf("ADR status %q is not proposed, accepted, rejected, deprecated, or superseded by a link", value),
			})
		}
		return nil
	}
	r.Add(Finding{
		Code: codeADRStatusMissing, Severity: Error, Path: rel,
		Message: "ADR has no **Status**: line",
	})
	return nil
}

// checkAppendices checks <layer>/appendices/<page-basename>/<name>.md in
// every used layer but decisions: the parent page must exist and link to
// the appendix (brief, decision 7).
func checkAppendices(r *Report, ps *pageSet, cfg *project.Config) error {
	for _, l := range cfg.Layers {
		if l.Skip || l.Name == "decisions" {
			continue
		}
		layerDir := cfg.LayerDir(l)
		appDir := path.Join(layerDir, appendicesName)
		groups, ok, err := listDir(ps.root, appDir)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		for _, g := range groups {
			groupRel := path.Join(appDir, g.name)
			if g.page {
				r.Add(Finding{
					Code: codeAppendixParentMissing, Severity: Error, Path: groupRel,
					Message: fmt.Sprintf("appendix is not in %s/<page-basename>/, so it has no parent page", appDir),
				})
				continue
			}
			if !g.dir {
				continue
			}
			if err := checkAppendixGroup(r, ps, layerDir, groupRel, g.name); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkAppendixGroup(r *Report, ps *pageSet, layerDir, groupRel, base string) error {
	files, _, err := listDir(ps.root, groupRel)
	if err != nil {
		return err
	}
	parent := path.Join(layerDir, base+".md")
	var linked map[string]bool
	parentInfo, statErr := ps.root.Stat(parent)
	switch {
	case statErr == nil && parentInfo.Mode().IsRegular():
		p, err := ps.get(parent)
		if err != nil {
			return err
		}
		if p.parsed == nil {
			r.Skip(Skipped{Path: parent, Code: skipStructureUnread, Reason: "appendix links not checked: " + p.reason})
			return nil
		}
		linked = linkedPaths(parent, p.parsed)
	case statErr != nil && !isNotExist(statErr) && !errors.Is(statErr, safefs.ErrSymlink):
		return statErr
	case errors.Is(statErr, safefs.ErrSymlink):
		return nil // the page scan already recorded the skip
	}
	for _, f := range files {
		if !f.page {
			continue
		}
		rel := path.Join(groupRel, f.name)
		switch {
		case linked == nil:
			r.Add(Finding{
				Code: codeAppendixParentMissing, Severity: Error, Path: rel,
				Message: fmt.Sprintf("parent page %s does not exist", parent),
			})
		case !linked[rel]:
			r.Add(Finding{
				Code: codeAppendixUnlinked, Severity: Error, Path: rel,
				Message: fmt.Sprintf("parent page %s does not link to this appendix", parent),
			})
		}
	}
	return nil
}

// checkIndexes checks the track roots, used layers and user type folders.
// A track index must also link its layers or populated user type folders.
// Populated other/ folders need an index and a track link, both advisory.
// Deeper folders and appendices/ are out of scope.
func checkIndexes(r *Report, ps *pageSet, cfg *project.Config) error {
	folders := []string{cfg.Tracks.Engineering}
	children := map[string][]string{}
	for _, track := range []string{cfg.Tracks.Engineering, cfg.Tracks.User} {
		if track == "" {
			continue
		}
		dir := path.Join(track, project.OtherName)
		pages, err := scaffold.PagesTree(ps.root, dir, "", []string{".md"})
		if err != nil {
			return err
		}
		if len(pages) > 0 {
			folders = append(folders, dir)
			children[track] = append(children[track], dir)
		}
	}
	if cfg.Tracks.User != "" {
		folders = append(folders, cfg.Tracks.User)
		for _, f := range templates.UserFolders {
			dir := path.Join(cfg.Tracks.User, f.Folder)
			folders = append(folders, dir)
			entries, _, err := listDir(ps.root, dir)
			if err != nil {
				return err
			}
			for _, e := range entries {
				if e.page && e.name != readmeName {
					children[cfg.Tracks.User] = append(children[cfg.Tracks.User], dir)
					break
				}
			}
		}
	}
	for _, l := range cfg.Layers {
		if !l.Skip {
			dir := cfg.LayerDir(l)
			folders = append(folders, dir)
			info, err := ps.root.Stat(path.Join(dir, readmeName))
			switch {
			case isNotExist(err), errors.Is(err, safefs.ErrSymlink):
			case err != nil:
				return err
			case info.Mode().IsRegular():
				children[cfg.Tracks.Engineering] = append(children[cfg.Tracks.Engineering], dir)
			}
		}
	}
	features := featureDir(cfg)
	for _, dir := range folders {
		if err := checkIndex(r, ps, cfg, dir, dir == features, children[dir]); err != nil {
			return err
		}
	}
	return nil
}

// unlinkedMessage is the message of index.page-unlinked. A page directly
// in the user track root can also go to a type folder or other/, so the
// message names lds survey.
func unlinkedMessage(cfg *project.Config, dir, readme string) string {
	msg := fmt.Sprintf("page is not linked from %s", readme)
	if cfg.Tracks.User != "" && dir == cfg.Tracks.User {
		msg += "; link it, or run lds survey to choose a user type folder or other/ for it"
	}
	return msg
}

// checkIndex applies the index rule to dir. When features is true, the
// .feature files in dir are pages too.
func checkIndex(r *Report, ps *pageSet, cfg *project.Config, dir string, features bool, folders []string) error {
	entries, ok, err := listDir(ps.root, dir)
	if err != nil || !ok {
		return err
	}
	var pages []string
	hasReadme, content := false, false
	for _, e := range entries {
		switch {
		case e.page && e.name == readmeName:
			hasReadme = true
		case e.page, features && e.feature:
			pages = append(pages, path.Join(dir, e.name))
			content = true
		case e.dir && e.name != appendicesName:
			content = true
		}
	}
	// Only populated other/ folders reach this rule. Their nested pages
	// count as content, but page-by-page index coverage is out of scope.
	if dir == path.Join(cfg.Tracks.Engineering, project.OtherName) ||
		(cfg.Tracks.User != "" && dir == path.Join(cfg.Tracks.User, project.OtherName)) {
		content = true
		pages = nil
	}
	readme := path.Join(dir, readmeName)
	if !hasReadme {
		if content {
			r.Add(Finding{
				Code: codeIndexReadmeMissing, Severity: Advisory, Path: dir,
				Message: fmt.Sprintf("folder has no %s to index its pages", readmeName),
			})
		}
		return nil
	}
	p, err := ps.get(readme)
	if err != nil {
		return err
	}
	if p.parsed == nil {
		r.Skip(Skipped{Path: readme, Code: skipStructureUnread, Reason: "index links not checked: " + p.reason})
		return nil
	}
	linked := linkedPaths(readme, p.parsed)
	decisions := survey.Decisions(ps.root, cfg.Tracks.User != "")
	for _, page := range pages {
		switch decisions[page].Disposition {
		case survey.DispShape, survey.DispMoveOther:
			continue // a source awaiting shaping is not a finished page
		}
		if !linked[page] {
			r.Add(Finding{
				Code: codeIndexPageUnlinked, Severity: Error, Path: page,
				Message: unlinkedMessage(cfg, dir, readme),
			})
		}
	}
	for _, folder := range folders {
		if !linked[folder] && !linked[path.Join(folder, readmeName)] {
			severity := Error
			if folder == path.Join(dir, project.OtherName) {
				severity = Advisory
			}
			r.Add(Finding{
				Code: codeIndexFolderUnlinked, Severity: severity, Path: folder,
				Message: fmt.Sprintf("folder is not linked from %s", readme),
			})
		}
	}
	return nil
}

// checkMaintenance reports old lds-old maintenance workflow copies. Other
// files in that folder, such as a project's own releasing.md, are not
// findings.
func checkMaintenance(r *Report, ps *pageSet, cfg *project.Config) error {
	dir := path.Join(cfg.Tracks.Engineering, maintenanceName)
	entries, ok, err := listDir(ps.root, dir)
	if err != nil || !ok {
		return err
	}
	present := map[string]bool{}
	for _, e := range entries {
		if e.page {
			present[e.name] = true
		}
	}
	for _, name := range maintenanceCopies {
		file := name + ".md"
		if present[file] {
			r.Add(Finding{
				Code: codeMaintenanceCopy, Severity: Error, Path: path.Join(dir, file),
				Message: "old maintenance workflow copy; the lds skill replaces it, so remove the file",
			})
		}
	}
	return nil
}
