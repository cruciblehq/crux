package recipe

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"sync"

	"github.com/cruciblehq/crux/xio"
)

const (
	logStreamKey    = "stream" // slog attribute naming the stream a line of step output came from.
	logStreamStdout = "stdout" // Value of logStreamKey for standard output.
	logStreamStderr = "stderr" // Value of logStreamKey for standard error.
	keptOutputLines = 40       // Lines of output kept to show when a step fails.
)

// One line of step output.
type outputLine struct {
	stream string // Stream the line came from.
	text   string // Line without its newline.
}

// Output of a Run step.
//
// Every line is logged at debug level as it arrives. The last lines are kept
// so they can be logged as errors when the step fails. Safe for concurrent
// use.
type stepOutput struct {
	mu    sync.Mutex   // Guards lines.
	lines []outputLine // Last lines written, oldest first.
}

// Returns a writer for the stream named stream.
//
// Empty lines are neither logged nor kept.
func (o *stepOutput) writer(stream string) io.Writer {
	return xio.NewLineWriter(func(text string) {
		if text == "" {
			return
		}
		slog.Debug(text, logStreamKey, stream)
		o.mu.Lock()
		defer o.mu.Unlock()
		o.lines = append(o.lines, outputLine{
			stream: stream,
			text:   text,
		})
		if len(o.lines) > keptOutputLines {
			o.lines = slices.Delete(o.lines, 0, 1)
		}
	})
}

// Logs the kept lines at error level.
//
// Does nothing when debug logging is enabled, since the lines were already
// logged as they arrived.
func (o *stepOutput) logAllErrors(ctx context.Context) {
	if slog.Default().Enabled(ctx, slog.LevelDebug) {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, line := range o.lines {
		slog.ErrorContext(ctx, line.text, logStreamKey, line.stream)
	}
}
