package cli

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/cruciblehq/crux/cmd/crux/internal"
	"github.com/cruciblehq/crux/dirs"
	"github.com/cruciblehq/utils-go/codec"
	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/file"
)

// Offers to report err, the failure of command, to the Crucible team.
//
// The report holds no data of the user ([crex.ReportOf]), and is saved so the
// user can read it first. crux asks before sending, and only in a terminal.
// Elsewhere it says where the report was saved. A report that cannot be saved
// or sent is not a failure of the command, so it is logged at debug level.
func offerReport(command string, err error) {
	r := crex.ReportOf(err)
	r.Context["version"] = internal.Build.String()
	r.Context["os"] = runtime.GOOS
	r.Context["arch"] = runtime.GOARCH
	r.Context["command"] = command

	path, saveErr := saveReport(r)
	if saveErr != nil {
		slog.Debug("report was not saved", "error", saveErr)
		return
	}
	if !file.IsTerminal(os.Stdin) || !file.IsTerminal(os.Stderr) {
		slog.Info(fmt.Sprintf("A report of this failure, without data of yours, was saved to %s.", path))
		return
	}
	question := fmt.Sprintf("Send a report of this failure to the Crucible team? It holds no data of yours, and you can read it at %s. [y/N] ", path)
	if !confirm(question) {
		return
	}
	if err := sendReport(context.Background(), r); err != nil {
		crex.LogError(slog.Default(), crex.From(err).
			Description("cannot send report").
			Err())
	}
}

// Writes r to a new file in [dirs.Reports] and returns its path.
//
// The file is readable only by the user, like everything crux keeps about
// them.
func saveReport(r crex.Report) (string, error) {
	const description = "cannot save report"
	data, err := codec.Encode(r, codec.JSON)
	if err != nil {
		return "", crex.From(err).
			Description(description).
			Blame(crex.BlameDeveloper).
			Err()
	}
	if err := os.MkdirAll(dirs.Reports(), file.OwnerDirMode); err != nil {
		return "", crex.From(crex.Explain(err)).
			Description(description).
			Err()
	}
	path := filepath.Join(dirs.Reports(), fmt.Sprintf("%s-%d.json", r.Fingerprint, time.Now().Unix()))
	if err := file.WriteFile(path, data, file.OwnerFileMode); err != nil {
		return "", crex.From(crex.Explain(err)).
			Description(description).
			Err()
	}
	return path, nil
}

// Sends r to the Crucible team.
//
// Placeholder until the report service exists: nothing is sent, and the
// returned error says so.
func sendReport(_ context.Context, _ crex.Report) error {
	return crex.Fail(ErrReportNotSent).
		Reason("the report service does not exist yet").
		Recovery("Keep the saved report, and share it with the Crucible team if you can.").
		Err()
}

// Asks question on standard error and returns whether the answer on standard
// input is yes.
func confirm(question string) bool {
	fmt.Fprint(os.Stderr, question)
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}
