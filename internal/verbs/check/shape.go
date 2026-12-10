package check

import (
	"errors"

	"github.com/procrastivity/lds/internal/safefs"
	"github.com/procrastivity/lds/internal/shape"
)

// codeShapeOpen marks a shape route that is not closed yet.
const codeShapeOpen = "shape.open"

// checkShape reports an open shape route: the shape manifest exists. The
// finding is advisory, so it never fails the run. A symlink on the
// manifest's path is not followed: the scan records it as a skip.
func checkShape(r *Report, t *safefs.Root) error {
	info, err := t.Stat(shape.File)
	switch {
	case isNotExist(err):
		return nil
	case errors.Is(err, safefs.ErrSymlink):
		r.Skip(Skipped{Path: shape.File, Code: skipScanSymlink, Reason: "symlink not followed"})
		return nil
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		r.Skip(Skipped{Path: shape.File, Code: skipScanNotRegular, Reason: "not a regular file"})
		return nil
	}
	r.Add(Finding{
		Code: codeShapeOpen, Severity: Advisory, Path: shape.File,
		Message: "a shape route is open; finish it with lds shape extract and lds shape close",
	})
	return nil
}
