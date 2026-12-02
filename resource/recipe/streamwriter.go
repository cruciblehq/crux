package recipe

import (
	"context"
	"io"
	"log/slog"

	"github.com/cruciblehq/utils-go/iox"
)

// slog attribute key identifying which standard stream a build log line
// originated from.
const logStreamKey = "stream"

// Returns an [io.Writer] that logs each line of the written bytes to the
// default slog logger at level.
//
// stream is attached to every log record as the "stream" attribute and
// identifies the source (e.g. "stdout", "stderr"). Empty lines are not logged.
// [io.Writer] carries no context, so each record gets an empty one. Safe for
// concurrent use.
func newStreamWriter(level slog.Level, stream string) io.Writer {
	return iox.NewLineWriter(func(line string) {
		if line != "" {
			slog.Log(context.Background(), level, line, logStreamKey, stream)
		}
	})
}
