package crex

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"
)

// ANSI escape codes for the terminal.
const (
	colorReset = "\033[0m" // Ends a color.
	colorFaint = "\033[2m" // Fades text, for the keys of fields.
)

// Indent of the lines of fields below the message of a record.
const fieldIndent = "  "

// Formats log records for people reading a terminal.
//
// A record takes one line, with its level and message. When the record holds
// a crex error, the line goes on with the reason and the recovery, as in
// "message: reason. Recovery.", and the cause goes on a line of its own below,
// unless the user is at fault. Verbose mode adds a line below the message for
// every other fact of the record and of its error, with the values aligned.
//
// Example output:
//
//	[info]: server started
//	[error]: cannot load config: file is missing. Run init first.
//	[error]: cannot save config: the disk could not be written. Free some space.
//	  cause: write /etc/app.yaml: no space left on device
//
// Example output in verbose mode:
//
//	[info]: server started
//	  host: localhost
//	  port: 8080
//	[error]: cannot save config: the disk could not be written. Free some space.
//	  cause:  write /etc/app.yaml: no space left on device
//	  path:   /etc/app.yaml
//	  blame:  system
//	  origin: example.com/app/config.Save (save.go:42)
type PrettyFormatter struct {
	UseColor bool // Whether to color the level and fade the keys, with ANSI escape codes.
	Verbose  bool // Whether to show every fact of the record below its message.
}

// Creates a new pretty formatter.
//
// If useColor is true, log levels are colored using ANSI escape codes.
// Verbose mode is disabled by default.
func NewPrettyFormatter(useColor bool) *PrettyFormatter {
	return &PrettyFormatter{UseColor: useColor}
}

// Writes a log record: its message on one line, then its fields one per line.
func (f *PrettyFormatter) Write(w io.Writer, rctx *RecordContext) error {
	var sb strings.Builder
	f.writeLevel(&sb, rctx)
	sb.WriteString(rctx.Record.Message)
	var errFields, attrFields []slog.Attr
	rctx.Record.Attrs(func(attr slog.Attr) bool {
		if errMap, ok := asCrexError(attr.Value.Resolve()); ok {
			writeErrorText(&sb, errMap)
			errFields = append(errFields, f.errorFields(errMap, rctx.Record.Message)...)
		} else if f.Verbose {
			attrFields = append(attrFields, flatten(attr)...)
		}
		return true
	})
	sb.WriteString("\n")
	f.writeFields(&sb, append(errFields, attrFields...))
	_, err := io.WriteString(w, sb.String())
	return err
}

// Writes the groups of the record, if any, and its level, as in "[error]: ".
func (f *PrettyFormatter) writeLevel(sb *strings.Builder, rctx *RecordContext) {
	if len(rctx.Groups) > 0 {
		fmt.Fprintf(sb, "%s ", strings.Join(rctx.Groups, "."))
	}
	level := strings.ToLower(rctx.Record.Level.String())
	if f.UseColor {
		level = fmt.Sprintf("%s%s%s", levelColor(rctx.Record.Level), level, colorReset)
	}
	fmt.Fprintf(sb, "[%s]: ", level)
}

// Writes the reason and the recovery of a crex error after the message, as in
// "message: reason. Recovery.".
func writeErrorText(sb *strings.Builder, errMap map[string]slog.Value) {
	if reason := errorText(errMap, attrReason); reason != "" {
		fmt.Fprintf(sb, ": %s", reason)
	}
	if recovery := errorText(errMap, attrRecovery); recovery != "" {
		fmt.Fprintf(sb, ". %s", recovery)
	}
}

// Returns the fields of a crex error, shown below the message of its record.
//
// The cause is shown unless the user is at fault, since it explains a failure
// the user did not cause. Verbose mode shows the cause in any case, then the
// description when the message does not say it, the details, the blame,
// whether trying again may succeed, and where in the code the error started.
func (f *PrettyFormatter) errorFields(errMap map[string]slog.Value, message string) []slog.Attr {
	if !f.Verbose {
		if errorText(errMap, attrBlame) == BlameUser.String() {
			return nil
		}
		return pick(errMap, attrCause)
	}
	var fields []slog.Attr
	if description := errorText(errMap, attrDescription); description != "" && description != message {
		fields = append(fields, slog.String(attrDescription, description))
	}
	fields = append(fields, pick(errMap, attrCause)...)
	if details, ok := errMap[attrDetails]; ok {
		fields = append(fields, details.Group()...)
	}
	return append(fields, pick(errMap, attrBlame, attrTransient, attrOrigin)...)
}

// Returns the attributes of a crex error under keys, in that order, leaving
// out the ones it does not have.
func pick(errMap map[string]slog.Value, keys ...string) []slog.Attr {
	var out []slog.Attr
	for _, key := range keys {
		if value, ok := errMap[key]; ok {
			out = append(out, slog.Any(key, value))
		}
	}
	return out
}

// Returns the text of the attribute key of a crex error, or the empty string
// when it has none.
func errorText(errMap map[string]slog.Value, key string) string {
	if value, ok := errMap[key]; ok {
		return value.String()
	}
	return ""
}

// Returns attr as fields: itself, or the attributes of its group, under keys
// joined with a dot, as in "request.method".
func flatten(attr slog.Attr) []slog.Attr {
	value := attr.Value.Resolve()
	if value.Kind() != slog.KindGroup {
		return []slog.Attr{slog.Any(attr.Key, value)}
	}
	var fields []slog.Attr
	for _, member := range value.Group() {
		for _, field := range flatten(member) {
			if attr.Key != "" {
				field.Key = fmt.Sprintf("%s.%s", attr.Key, field.Key)
			}
			fields = append(fields, field)
		}
	}
	return fields
}

// Writes fields one per line, indented below the message, with their values
// aligned.
//
// A value of more than one line keeps its alignment on the next lines.
func (f *PrettyFormatter) writeFields(sb *strings.Builder, fields []slog.Attr) {
	width := 0
	for _, field := range fields {
		width = max(width, len(field.Key))
	}
	continuation := fmt.Sprintf("\n%s", strings.Repeat(" ", len(fieldIndent)+width+2))
	for _, field := range fields {
		key := fmt.Sprintf("%s:", field.Key)
		if f.UseColor {
			key = fmt.Sprintf("%s%s%s", colorFaint, key, colorReset)
		}
		padding := strings.Repeat(" ", width-len(field.Key)+1)
		value := strings.ReplaceAll(formatValue(field.Value), "\n", continuation)
		fmt.Fprintf(sb, "%s%s%s%s\n", fieldIndent, key, padding, value)
	}
}

// Returns the text of the value of a field.
func formatValue(v slog.Value) string {
	switch v.Kind() {
	case slog.KindDuration:
		return v.Duration().String()
	case slog.KindTime:
		return v.Time().Format(time.TimeOnly)
	default:
		return v.String()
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
