package crex

import (
	"io"
	"log/slog"
	"os"

	"golang.org/x/term"
)

// How a program writes its log.
type LogOptions struct {
	Quiet   bool // Whether to write only warnings and errors.
	Verbose bool // Whether to write every fact of each record.
	Debug   bool // Whether to write debug records.
	JSON    bool // Whether to write JSON lines rather than text.
}

// Log of a program, which keeps its records until [Logger.Start].
type Logger struct {
	*slog.Logger                // Logger the program logs with.
	level        *slog.LevelVar // Lowest level the log writes.
	handler      Handler        // Handler that keeps the records until it has a formatter.
}

// Creates the log of the program called name, whose records are grouped
// under name.
//
// The log keeps records of every level until [Logger.Start]. It then writes
// those at debug level or above when debug is set, warn when quiet is set,
// and info otherwise. Programs pass the values their build sets.
func NewLogger(name string, debug, quiet bool) *Logger {
	level := new(slog.LevelVar)
	level.Set(levelOf(debug, quiet))
	handler := NewHandler(level)
	return &Logger{
		Logger:  slog.New(handler.WithGroup(name)),
		level:   level,
		handler: handler,
	}
}

// Writes the records of l to stderr as opts ask, those it kept first.
//
// A level in opts (Debug or Quiet) overrides the level given to [NewLogger].
// Text is colored when stderr is a terminal.
func (l *Logger) Start(opts LogOptions) {
	l.start(opts, os.Stderr, term.IsTerminal(int(os.Stderr.Fd())))
}

// Writes the records of l to stream as opts ask, those it kept first. Text
// is colored when color is set.
func (l *Logger) start(opts LogOptions, stream io.Writer, color bool) {
	if opts.Debug || opts.Quiet {
		l.level.Set(levelOf(opts.Debug, opts.Quiet))
	}
	var formatter Formatter = &PrettyFormatter{
		UseColor: color,
		Verbose:  opts.Verbose,
	}
	if opts.JSON {
		formatter = &JSONFormatter{Verbose: opts.Verbose}
	}
	l.handler.SetStream(stream).SetFormatter(formatter)

	// The stream is where a failure to write would be reported.
	_, _ = l.handler.Flush()
}

// Returns debug when debug is set, warn when quiet is set, and info
// otherwise.
func levelOf(debug, quiet bool) slog.Level {
	switch {
	case debug:
		return slog.LevelDebug
	case quiet:
		return slog.LevelWarn
	default:
		return slog.LevelInfo
	}
}
