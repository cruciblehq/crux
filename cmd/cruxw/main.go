package main

import (
	"log/slog"
	"os"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/worker/assignment"
	"github.com/cruciblehq/crux/worker/server"
)

// Serves the socket of the worker that the agent assigns, until the agent
// closes the channel to this process.
func main() {
	logger := slog.New(crex.NewHandler(slog.LevelInfo).SetFormatter(&crex.JSONFormatter{Verbose: true}))
	slog.SetDefault(logger)
	logger.Info("starting cruxw", "version", Build.String())
	if err := run(logger); err != nil {
		crex.LogError(logger, err)
		os.Exit(1)
	}
}

// Takes up the socket and the channel the agent hands this process, and
// serves the socket until the agent closes the channel.
func run(logger *slog.Logger) error {
	ch, listener, err := assignment.Inherit()
	if err != nil {
		return crex.From(err).
			Description("cannot serve the socket of a worker").
			Recovery("Leave cruxw to the agent, which starts it for each worker.").
			Err()
	}
	return server.Serve(listener, ch, logger)
}
