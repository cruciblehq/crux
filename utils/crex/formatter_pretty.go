package crex

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"
)

// ANSI escape code to reset terminal color.
const colorReset = "\033[0m"

// Formats log records for human-readable TTY output.
//
// The formatter outputs log records with optional ANSI color codes for log
// levels. Crex errors are detected automatically and formatted as "message:
// reason. recovery" instead of key=value pairs.
//
// When verbose mode is disabled (default), only the message and crex error
// info are shown. When enabled, all attributes are included.
//
// Example output (non-verbose):
//
//	[info]: server started
//	[error]: cannot load config: file is missing. Run init first.
//	[error]: cannot save config: the disk could not be written. Free some space.
//	  cause: write /etc/app.yaml: no space left on device
//
// Example output (verbose):
//
//	[info]: server started port=8080 host=localhost
//	[error]: cannot load config: file is missing. Run init first. class=user
type PrettyFormatter struct {
	UseColor bool // Whether to colorize log levels using ANSI escape codes.
	Verbose  bool // Whether to include all attributes in the output.
}

// Creates a new pretty formatter.
//
// If useColor is true, log levels are colored using ANSI escape codes.
// Verbose mode is disabled by default.
func NewPrettyFormatter(useColor bool) *PrettyFormatter {
	return &PrettyFormatter{UseColor: useColor}
}

// Writes a log record as a human-readable line.
func (f *PrettyFormatter) Write(w io.Writer, rctx *RecordContext) error {
	var sb strings.Builder

	// Groups prefix
	if len(rctx.Groups) > 0 {
		sb.WriteString(strings.Join(rctx.Groups, "."))
		sb.WriteString(" ")
	}

	// Level
	sb.WriteString("[")
	if f.UseColor {
		sb.WriteString(levelColor(rctx.Record.Level))
	}
	sb.WriteString(strings.ToLower(rctx.Record.Level.String()))
	if f.UseColor {
		sb.WriteString(colorReset)
	}
	sb.WriteString("]: ")

	// Write message with interpolated attributes
	f.writeMessage(&sb, rctx)

	sb.WriteString("\n")
	_, err := w.Write([]byte(sb.String()))
	return err
}

// Writes the message, handling crex errors specially.
func (f *PrettyFormatter) writeMessage(sb *strings.Builder, rctx *RecordContext) {
	sb.WriteString(rctx.Record.Message)

	// Single pass through attributes
	rctx.Record.Attrs(func(attr slog.Attr) bool {
		// Resolve LogValuer if present
		resolvedValue := attr.Value.Resolve()

		if errMap, ok := asCrexError(resolvedValue); ok {
			f.writeCrexError(sb, errMap)
			return true
		}
		if f.Verbose {
			f.writeInlineAttr(sb, attr)
		}
		return true
	})
}

// Writes an attribute inline in the message.
func (f *PrettyFormatter) writeInlineAttr(sb *strings.Builder, attr slog.Attr) {
	sb.WriteString(" ")
	sb.WriteString(attr.Key)
	sb.WriteString("=")
	sb.WriteString(formatValue(attr.Value))
}

// Formats a slog.Value for inline display.
func formatValue(v slog.Value) string {
	switch v.Kind() {
	case slog.KindDuration:
		return v.Duration().String()
	case slog.KindTime:
		return v.Time().Format(time.TimeOnly)
	case slog.KindGroup:
		var parts []string
		for _, attr := range v.Group() {
			parts = append(parts, fmt.Sprintf("%s=%s", attr.Key, formatValue(attr.Value)))
		}
		return fmt.Sprintf("{%s}", strings.Join(parts, " "))
	default:
		return v.String()
	}
}

// Writes the reason and recovery of a crex error after the message, in
// "message: reason. recovery" format.
//
// The cause of an error that is not a user error goes on its own line, since
// the reason never holds the text of another error and the cause is what
// explains such a failure. Verbose mode shows it with the other attributes.
func (f *PrettyFormatter) writeCrexError(sb *strings.Builder, errMap map[string]slog.Value) {
	if reason, ok := errMap[attrReason]; ok && reason.String() != "" {
		sb.WriteString(": ")
		sb.WriteString(reason.String())
	}

	if recovery, ok := errMap[attrRecovery]; ok && recovery.String() != "" {
		sb.WriteString(". ")
		sb.WriteString(recovery.String())
	}

	if !f.Verbose {
		class, hasClass := errMap[attrClass]
		if cause, ok := errMap[attrCause]; ok && hasClass && class.String() != string(ErrorClassUser) {
			sb.WriteString("\n  cause: ")
			sb.WriteString(cause.String())
		}
	}

	// In verbose mode, include additional error details
	if f.Verbose {
		for key, val := range errMap {
			if key == attrReason || key == attrRecovery || key == attrDescription || key == crexErrorMarker {
				continue
			}
			sb.WriteString(" ")
			sb.WriteString(key)
			sb.WriteString("=")
			sb.WriteString(formatValue(val))
		}
	}
}

// Returns the attributes of a crex error group, and whether val is one.
//
// A group is a crex error when it carries the sentinel marker.
func asCrexError(val slog.Value) (map[string]slog.Value, bool) {
	if val.Kind() != slog.KindGroup {
		return nil, false
	}

	errMap := make(map[string]slog.Value)
	for _, attr := range val.Group() {
		errMap[attr.Key] = attr.Value
	}

	// Check for crex error sentinel marker
	if marker, ok := errMap[crexErrorMarker]; !ok || !marker.Bool() {
		return nil, false
	}

	return errMap, true
}

// Returns the ANSI color code for a log level.
func levelColor(level slog.Level) string {
	switch level {
	case slog.LevelDebug:
		return "\033[37m" // White
	case slog.LevelInfo:
		return "\033[32m" // Green
	case slog.LevelWarn:
		return "\033[33m" // Yellow
	case slog.LevelError:
		return "\033[31m" // Red
	default:
		return "\033[0m" // Reset
	}
}
