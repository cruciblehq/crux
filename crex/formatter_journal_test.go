package crex

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func writeJournal(t *testing.T, f *JournalFormatter, record slog.Record) string {
	t.Helper()
	var buf bytes.Buffer
	if err := f.Write(&buf, &RecordContext{Record: record}); err != nil {
		t.Fatalf("Write() = %v, want nil", err)
	}
	return buf.String()
}

func TestJournalFormatterFields(t *testing.T) {
	record := slog.NewRecord(time.Now(), slog.LevelWarn, "server restarted", 0)
	record.AddAttrs(slog.Group("worker", slog.String("service", "api")))

	got := writeJournal(t, &JournalFormatter{Identifier: "cruxw"}, record)

	for _, want := range []string{"MESSAGE=server restarted\n", "PRIORITY=4\n", "SYSLOG_IDENTIFIER=cruxw\n", "WORKER_SERVICE=api\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("entry = %q, want %q in it", got, want)
		}
	}
}

func TestJournalFormatterNoIdentifier(t *testing.T) {
	got := writeJournal(t, &JournalFormatter{}, slog.NewRecord(time.Now(), slog.LevelInfo, "m", 0))
	if strings.Contains(got, "SYSLOG_IDENTIFIER") {
		t.Errorf("entry = %q, want no identifier", got)
	}
}

func TestJournalFormatterCrexError(t *testing.T) {
	err := From(io.ErrShortWrite).
		Description("failed to save").
		Reason("the disk could not be written").
		Recovery("Free some space.").
		Blame(BlameSystem).
		Err()
	record := slog.NewRecord(time.Now(), slog.LevelError, "failed to save", 0)
	record.AddAttrs(slog.Any("error", err))

	got := writeJournal(t, &JournalFormatter{}, record)

	for _, want := range []string{"MESSAGE=failed to save: the disk could not be written. Free some space.\n", "PRIORITY=3\n", "ERROR_BLAME=system\n", "ERROR_CAUSE=short write\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("entry = %q, want %q in it", got, want)
		}
	}
	if strings.Contains(got, "CRUX") {
		t.Errorf("entry = %q, want no error marker", got)
	}
}

func TestJournalFormatterMultilineValue(t *testing.T) {
	record := slog.NewRecord(time.Now(), slog.LevelInfo, "two\nlines", 0)

	got := writeJournal(t, &JournalFormatter{}, record)

	var size [8]byte
	binary.LittleEndian.PutUint64(size[:], uint64(len("two\nlines")))
	if want := fmt.Sprintf("MESSAGE\n%s%s\n", size[:], "two\nlines"); !strings.HasPrefix(got, want) {
		t.Errorf("entry = %q, want it to start with %q", got, want)
	}
}

func TestJournalFormatterOneWrite(t *testing.T) {
	record := slog.NewRecord(time.Now(), slog.LevelInfo, "m", 0)
	record.AddAttrs(slog.String("a", "1"), slog.String("b", "2"))
	var w countingWriter

	if err := (&JournalFormatter{}).Write(&w, &RecordContext{Record: record}); err != nil {
		t.Fatal(err)
	}
	if w.writes != 1 {
		t.Errorf("writes = %d, want 1, so a datagram socket sends the entry whole", w.writes)
	}
}

type countingWriter struct {
	writes int
}

func (w *countingWriter) Write(p []byte) (int, error) {
	w.writes++
	return len(p), nil
}

func TestJournalPriority(t *testing.T) {
	cases := []struct {
		level slog.Level
		want  int
	}{
		{slog.LevelDebug, journalDebug},
		{slog.LevelInfo, journalInfo},
		{slog.LevelWarn, journalWarning},
		{slog.LevelError, journalError},
		{slog.LevelError + 4, journalError},
	}
	for _, c := range cases {
		if got := journalPriority(c.level); got != c.want {
			t.Errorf("journalPriority(%v) = %d, want %d", c.level, got, c.want)
		}
	}
}

func TestJournalKey(t *testing.T) {
	if got := journalKey("worker.blueprint-name"); got != "WORKER_BLUEPRINT_NAME" {
		t.Errorf("journalKey() = %q, want %q", got, "WORKER_BLUEPRINT_NAME")
	}
	if got := journalKey("_hidden"); got != "HIDDEN" {
		t.Errorf("journalKey(_hidden) = %q, want %q", got, "HIDDEN")
	}
	if got := journalKey("."); got != "" {
		t.Errorf("journalKey(.) = %q, want empty", got)
	}
	if got := journalKey(strings.Repeat("a", 80)); len(got) != journalKeyMax {
		t.Errorf("len(journalKey()) = %d, want %d", len(got), journalKeyMax)
	}
}
