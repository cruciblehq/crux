package recipe

import (
	"context"
	"fmt"
	"log/slog"
	"testing"
)

type captureHandler struct {
	level   slog.Level
	records *[]slog.Record
}

func (h captureHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.level
}

func (h captureHandler) Handle(_ context.Context, r slog.Record) error {
	*h.records = append(*h.records, r)
	return nil
}

func (h captureHandler) WithAttrs([]slog.Attr) slog.Handler {
	return h
}

func (h captureHandler) WithGroup(string) slog.Handler {
	return h
}

func captureLogs(t *testing.T, level slog.Level) *[]slog.Record {
	t.Helper()
	var records []slog.Record
	prev := slog.Default()
	slog.SetDefault(slog.New(captureHandler{
		level:   level,
		records: &records,
	}))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &records
}

func TestStepOutputLogsAtDebug(t *testing.T) {
	records := captureLogs(t, slog.LevelDebug)
	var out stepOutput
	w := out.writer(logStreamStdout)

	if _, err := w.Write([]byte("hello ")); err != nil {
		t.Fatal(err)
	}
	if len(*records) != 0 {
		t.Fatalf("len(records) = %d after a partial line, want 0", len(*records))
	}
	if _, err := w.Write([]byte("world\n\nsecond\n")); err != nil {
		t.Fatal(err)
	}

	if len(*records) != 2 {
		t.Fatalf("len(records) = %d, want 2", len(*records))
	}
	r := (*records)[0]
	if r.Message != "hello world" || r.Level != slog.LevelDebug {
		t.Errorf("record = %q at %s, want %q at DEBUG", r.Message, r.Level, "hello world")
	}
	var stream string
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == logStreamKey {
			stream = a.Value.String()
		}
		return true
	})
	if stream != logStreamStdout {
		t.Errorf("stream = %q, want %q", stream, logStreamStdout)
	}
}

func TestStepOutputLogAllErrors(t *testing.T) {
	records := captureLogs(t, slog.LevelInfo)
	var out stepOutput
	w := out.writer(logStreamStderr)
	for i := range keptOutputLines + 5 {
		fmt.Fprintf(w, "line %d\n", i)
	}

	out.logAllErrors(context.Background())

	if len(*records) != keptOutputLines {
		t.Fatalf("len(records) = %d, want %d", len(*records), keptOutputLines)
	}
	first := (*records)[0]
	if first.Message != "line 5" || first.Level != slog.LevelError {
		t.Errorf("first record = %q at %s, want %q at ERROR", first.Message, first.Level, "line 5")
	}
}

func TestStepOutputLogAllErrorsSkippedAtDebug(t *testing.T) {
	records := captureLogs(t, slog.LevelDebug)
	var out stepOutput
	fmt.Fprintln(out.writer(logStreamStderr), "failed")

	out.logAllErrors(context.Background())

	if len(*records) != 1 {
		t.Errorf("len(records) = %d, want 1", len(*records))
	}
}
