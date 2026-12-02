package internal

import "log/slog"

// Level of the CLI logger.
//
// The handler reads it on every record, so the CLI can change it after the
// logger is created, once flags are parsed.
var LogLevel slog.LevelVar
