package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alecthomas/kong"
	"github.com/cruciblehq/crux/companion/control"
	"github.com/cruciblehq/crux/companion/server"
	"github.com/cruciblehq/crux/crex"
)

// Grace period for requests in progress to finish once a signal stops cruxw.
const shutdownTimeout = 10 * time.Second

// The program's name, in its usage and its log.
const programName = "cruxw"

// Messages of errors from [run].
const (
	descServe     = "failed to serve a worker's socket"
	recoveryAgent = "Leave cruxw to the agent, which starts it for each worker."
)

// Exit codes of cruxw.
const (
	exitSuccess = 0 // cruxw stopped when the agent closed the control connection or asked it to stop.
	exitFailure = 1 // cruxw failed.
	exitUsage   = 2 // The command line is wrong.
)

// Starts the log, reads the command line, and serves the assigned worker's
// socket, until the agent stops this process.
//
// The log goes to journald through the socket the agent hands this process.
// Without one, it goes to standard error.
func main() {
	log := crex.NewLogger(programName, debugBuild, quietBuild)
	slog.SetDefault(log.Logger)

	var opts options
	kong.Parse(&opts, parserOptions()...)
	journal, err := control.InheritJournal()
	if err != nil {
		log.Start(crex.LogOptions(opts.Log))
		crex.LogError(context.Background(), err)
	} else {
		log.StartJournal(crex.LogOptions(opts.Log), newJournalWriter(journal))
	}

	log.Info("starting cruxw", "version", buildInfo.String())
	if err := run(); err != nil {
		crex.LogError(context.Background(), err)
		os.Exit(exitFailure)
	}
	log.Info("cruxw stopped")
}

// Exits cruxw for kong.
//
// kong exits with a code other than 0 only when the command line does not
// parse, which is [exitUsage].
func exitParse(code int) {
	if code != exitSuccess {
		code = exitUsage
	}
	os.Exit(code)
}

// Confines cruxw, takes up the socket and the control connection the agent
// hands this process, and serves the socket until the agent closes the control
// connection or a termination signal arrives. A second signal stops cruxw at
// once.
func run() error {
	if err := confine(); err != nil {
		return crex.From(err).
			Description(descServe).
			Recovery(recoveryAgent).
			Err()
	}
	ctl, listener, err := control.Inherit()
	if err != nil {
		return crex.From(err).
			Description(descServe).
			Recovery(recoveryAgent).
			Err()
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)

	return server.Serve(ctx, listener, ctl, shutdownTimeout)
}
