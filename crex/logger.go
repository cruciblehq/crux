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

// Log of a program, which keeps its records until [Logger.Start] or [Logger.StartJournal].
type Logger struct {
	*slog.Logger                // Logger the program logs with.
	name         string         // Name of the program.
	level        *slog.LevelVar // Lowest level the log writes.
	handler      Handler        // Handler that keeps the records until it has a formatter.
}

// Creates the log of the program called name, whose records are grouped under name.
//
// The log keeps records of every level until it starts. It then writes those
// at debug level or above when debug is set, warn when quiet is set, and info
// otherwise. Programs pass the values their build sets.
func NewLogger(name string, debug, quiet bool) *Logger {
	level := new(slog.LevelVar)
	level.Set(levelOf(debug, quiet))
	handler := NewHandler(level)
	return &Logger{
		Logger:  slog.New(handler.WithGroup(name)),
		name:    name,
		level:   level,
		handler: handler,
	}
}

// Writes the records of l to stderr as opts ask, those it kept first.
//
// A level in opts (Debug or Quiet) overrides the level given to [NewLogger].
// Text is colored when stderr is a terminal.
func (l *Logger) Start(opts LogOptions) {
	l.start(opts, os.Stderr, formatterFor(opts, term.IsTerminal(int(os.Stderr.Fd()))))
}

// Returns the formatter of a log written as opts ask, with colored text when
// color is set.
func formatterFor(opts LogOptions, color bool) Formatter {
	if opts.JSON {
		return &JSONFormatter{Verbose: opts.Verbose}
	}
	return &PrettyFormatter{
		UseColor: color,
		Verbose:  opts.Verbose,
	}
}

// Writes the records of l to journal, a socket of journald, one entry for
// each, those it kept first ([JournalFormatter]).
//
// A level in opts (Debug or Quiet) overrides the level given to [NewLogger].
// Verbose and JSON do not apply, since every entry holds every fact of its
// record, and journald keeps its own format. Each write to journal must send
// one whole entry.
func (l *Logger) StartJournal(opts LogOptions, journal io.Writer) {
	l.start(opts, journal, &JournalFormatter{Identifier: l.name})
}

// Writes the records of l to stream with formatter, at the level opts ask,
// those it kept first.
func (l *Logger) start(opts LogOptions, stream io.Writer, formatter Formatter) {
	if opts.Debug || opts.Quiet {
		l.level.Set(levelOf(opts.Debug, opts.Quiet))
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
