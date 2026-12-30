package main

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xos"
)

// Saves a report of err.
//
// The report holds none of the user's data ([crex.ReportOf]). Nothing is sent.
// A report that cannot be saved is not a failure of the command, so it is logged
// at debug level.
func keepReport(command string, err error) {
	r := crex.ReportOf(err)
	r.Context["version"] = buildInfo.String()
	r.Context["os"] = runtime.GOOS
	r.Context["arch"] = runtime.GOARCH
	r.Context["command"] = command

	path, saveErr := saveReport(r)
	if saveErr != nil {
		slog.Debug("report was not saved", "error", saveErr)
		return
	}
	slog.Debug("report saved", "path", path)
}

// Writes r to a new file in [reportsDir] and returns its path.
//
// The file is readable only by the user, like everything crux keeps about
// them.
func saveReport(r crex.Report) (string, error) {
	const description = "failed to save report"
	data, err := codec.Encode(r, codec.JSON)
	if err != nil {
		return "", crex.From(err).
			Description(description).
			Blame(crex.BlameDeveloper).
			Err()
	}
	if err := os.MkdirAll(reportsDir(), xos.OwnerDirMode); err != nil {
		return "", crex.From(crex.Explain(err)).
			Description(description).
			Err()
	}
	path := filepath.Join(reportsDir(), fmt.Sprintf("%s-%d.json", r.Fingerprint, time.Now().Unix()))
	if err := xos.WriteFile(path, data, xos.OwnerFileMode); err != nil {
		return "", crex.From(crex.Explain(err)).
			Description(description).
			Err()
	}
	return path, nil
}
