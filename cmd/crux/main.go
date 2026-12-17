package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/cruciblehq/crux/crex"
)

// The program's name, to show in usage and logs.
const programName = "crux"

// Exit codes of crux.
const (
	exitSuccess     = 0   // The command succeeded.
	exitFailure     = 1   // The command failed.
	exitUsage       = 2   // The command line is wrong.
	exitInterrupted = 130 // The user interrupted the command, as 128 plus the number of SIGINT.
)

// Starts the log, runs the command of the command line, and exits with the
// code the command ends with.
func main() {
	log := crex.NewLogger(programName, debugBuild, quietBuild)
	slog.SetDefault(log.Logger)

	log.Debug("starting crux",
		"version", buildInfo.String(),
		"pid", os.Getpid(),
		"cwd", cwd(),
		"args", os.Args,
	)

	ctx, stop := setUpSignalHandler()
	code := execute(ctx, log)
	stop()
	os.Exit(code)
}

// Exits crux for kong.
//
// kong exits with a code other than 0 only when the command line does not
// parse, which is [exitUsage].
func exitParse(code int) {
	if code != exitSuccess {
		code = exitUsage
	}
	os.Exit(code)
}

// Sets up a signal handler.
//
// The handler cancels a context on the first SIGINT or SIGTERM received. After
// the first signal, default behaviour is restored so a second signal terminates
// the process immediately.
func setUpSignalHandler() (context.Context, context.CancelFunc) {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)

	// Restore default behaviour on second signal.
	go func() {
		<-ctx.Done()
		stop()
	}()

	return ctx, stop
}

// Returns the current working directory or "(unknown)".
func cwd() string {
	cwd, err := os.Getwd()
	if err != nil {
		return "(unknown)"
	}
	return cwd
}
