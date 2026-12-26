package crex

import (
	"bytes"
	"encoding/binary"
	"io"
	"log/slog"
	"strconv"
	"strings"
)

// Longest name journald accepts for a field.
const journalKeyMax = 64

// Priorities of journal entries, as syslog numbers them.
const (
	journalError   = 3 // Error records.
	journalWarning = 4 // Warning records.
	journalInfo    = 6 // Informational records.
	journalDebug   = 7 // Debug records.
)

// Formats log records as entries of journald's native protocol, one entry for
// each call to the writer, so a datagram socket sends each in one datagram.
//
// MESSAGE holds the message, and for a crex error its reason and recovery, as
// in "message: reason. Recovery.". PRIORITY holds the level and SYSLOG_IDENTIFIER
// holds Identifier, when it is set. Every attribute of the record, its crex
// errors' facts included, becomes a field of its own, named after its key in
// capitals with every other character replaced by an underscore, as in
// WORKER_SERVICE for worker.service. journald adds the sender's process, user,
// and cgroup, which the kernel reports.
type JournalFormatter struct {
	Identifier string // Name of the program the entries come from; empty for none.
}

// Writes a log record as one journal entry.
func (f *JournalFormatter) Write(w io.Writer, rctx *RecordContext) error {
	var message strings.Builder
	message.WriteString(rctx.Record.Message)
	var fields []slog.Attr
	rctx.Record.Attrs(func(attr slog.Attr) bool {
		if errMap, ok := asCrexError(attr.Value.Resolve()); ok {
			writeErrorText(&message, errMap)
		}
		fields = append(fields, flatten(attr)...)
		return true
	})
	var entry bytes.Buffer
	writeJournalField(&entry, "MESSAGE", message.String())
	writeJournalField(&entry, "PRIORITY", strconv.Itoa(journalPriority(rctx.Record.Level)))
	if f.Identifier != "" {
		writeJournalField(&entry, "SYSLOG_IDENTIFIER", f.Identifier)
	}
	for _, field := range fields {
		key := journalKey(field.Key)
		if key == "" || strings.HasSuffix(field.Key, crexErrorMarker) {
			continue
		}
		writeJournalField(&entry, key, formatValue(field.Value))
	}
	if _, err := w.Write(entry.Bytes()); err != nil {
		return From(Explain(err)).
			Reason("the journal entry could not be written").
			Err()
	}
	return nil
}

// Returns the priority of a journal entry at level.
func journalPriority(level slog.Level) int {
	switch {
	case level >= slog.LevelError:
		return journalError
	case level >= slog.LevelWarn:
		return journalWarning
	case level >= slog.LevelInfo:
		return journalInfo
	default:
		return journalDebug
	}
}

// Returns key as a journal field's name: in capitals, with every character
// other than a letter, a digit, or an underscore replaced by an underscore,
// without leading underscores, which journald keeps for its own fields, and
// no longer than journald accepts. Returns the empty string when nothing is
// left.
func journalKey(key string) string {
	name := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		default:
			return '_'
		}
	}, key)
	name = strings.TrimLeft(name, "_")
	if len(name) > journalKeyMax {
		name = name[:journalKeyMax]
	}
	return name
}

// Writes the field key with value to entry.
//
// A value with a newline is written in the binary form, its size first, since
// a newline ends a field in the text form.
func writeJournalField(entry *bytes.Buffer, key, value string) {
	entry.WriteString(key)
	if !strings.Contains(value, "\n") {
		entry.WriteByte('=')
		entry.WriteString(value)
		entry.WriteByte('\n')
		return
	}
	entry.WriteByte('\n')
	_ = binary.Write(entry, binary.LittleEndian, uint64(len(value)))
	entry.WriteString(value)
	entry.WriteByte('\n')
}
