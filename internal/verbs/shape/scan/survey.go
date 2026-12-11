package scan

import (
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/procrastivity/lds/internal/project"
	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/scaffold"
	"github.com/procrastivity/lds/internal/shape"
	"github.com/procrastivity/lds/internal/survey"
)

// surveyReason is the reason of an entry that a survey disposition
// writes.
const surveyReason = "the survey sets the disposition move-other"

// Added is a whole-file entry that the run wrote from the survey.
type Added struct {
	// ID is the id of the new entry.
	ID string `json:"id"`
	// File is the source that the entry moves whole.
	File string `json:"file"`
	// To is the target page, in the other/ folder of a track.
	To string `json:"to"`
}

// surveyFiles are the files that the survey state gives to a scan.
type surveyFiles struct {
	// scan lists each file with the disposition shape or move-other.
	scan []string
	// moveOther maps each move-other file to its track.
	moveOther map[string]string
}

// loadSurvey reads the survey state of the project. It returns nil when no
// state exists. A state that does not parse is a survey.CodeInvalid
// refusal.
func loadSurvey(root *safefs.Root, cfg *project.Config) (*surveyFiles, error) {
	present, err := scaffold.Probe(root, verb, survey.File)
	if err != nil || !present {
		return nil, err
	}
	data, err := root.ReadFile(survey.File, scaffold.MaxStateBytes)
	if err != nil {
		return nil, fmt.Errorf("%s: reading %s: %w", verb, survey.File, scaffold.UnwrapPath(err))
	}
	st, err := survey.Parse(survey.File, data)
	if err != nil {
		return nil, err
	}
	if err := st.Validate(survey.File, cfg.Tracks.User != ""); err != nil {
		return nil, err
	}
	out := &surveyFiles{moveOther: map[string]string{}}
	for _, p := range st.Paths() {
		switch it := st.Files[p]; it.Disposition {
		case survey.DispShape:
			out.scan = append(out.scan, p)
		case survey.DispMoveOther:
			out.scan = append(out.scan, p)
			out.moveOther[p] = it.Track
		}
	}
	return out, nil
}

// OtherTarget is the page that a move-other file gets (survey spec, "With
// the shape route"). The page is in the other/ folder of the track, and it
// keeps the path of the file below the user track root. A file below the
// engineering track root keeps its path below that root. Any other file
// keeps its path below the project root.
func OtherTarget(cfg *project.Config, file, track string) string {
	other := path.Join(cfg.Tracks.Engineering, project.OtherName)
	if track == survey.TrackUser {
		other = path.Join(cfg.Tracks.User, project.OtherName)
	}
	rel := file
	for _, root := range []string{cfg.Tracks.User, cfg.Tracks.Engineering} {
		if root != "" && strings.HasPrefix(file, root+"/") {
			rel = strings.TrimPrefix(file, root+"/")
			break
		}
	}
	return path.Join(other, rel)
}

// planEntries returns the whole-file entry of each move-other file that
// has a recorded source with lines and that no entry or exclusion of m
// names yet. The entries come in path order.
func planEntries(cfg *project.Config, m *shape.Manifest, sources map[string]shape.Source, sv *surveyFiles) []shape.Entry {
	used := map[string]bool{}
	named := map[string]bool{}
	for _, e := range m.Entries {
		used[e.ID] = true
		for _, s := range e.From {
			named[s.File] = true
		}
	}
	for _, x := range m.Excluded {
		named[x.File] = true
	}
	var out []shape.Entry
	for _, p := range slices.Sorted(maps.Keys(sv.moveOther)) {
		src, ok := sources[p]
		if !ok || src.Lines == 0 || named[p] {
			continue
		}
		id := uniqueID(entryID(p), used)
		used[id] = true
		out = append(out, shape.Entry{
			ID:         id,
			From:       []shape.Span{{File: p, Lines: shape.Range{Start: 1, End: src.Lines}}},
			To:         OtherTarget(cfg, p, sv.moveOther[p]),
			Confidence: shape.ConfidenceHigh,
			Reason:     surveyReason,
		})
	}
	return out
}

var nonID = regexp.MustCompile(`[^a-z0-9]+`)

// entryID makes an entry id from a file path: lowercase letters and
// digits in words joined by single hyphens, without the extension.
func entryID(file string) string {
	base := strings.TrimSuffix(file, path.Ext(file))
	id := strings.Trim(nonID.ReplaceAllString(strings.ToLower(base), "-"), "-")
	if id == "" {
		return "file"
	}
	return id
}

// uniqueID returns id, or id-2, id-3 and so on, the first that used lacks.
func uniqueID(id string, used map[string]bool) string {
	if !used[id] {
		return id
	}
	for n := 2; ; n++ {
		if c := fmt.Sprintf("%s-%d", id, n); !used[c] {
			return c
		}
	}
}
