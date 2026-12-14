package crex

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestLevelOf(t *testing.T) {
	if got := levelOf(false, false); got != slog.LevelInfo {
		t.Errorf("levelOf(false, false) = %v, want %v", got, slog.LevelInfo)
	}
	if got := levelOf(false, true); got != slog.LevelWarn {
		t.Errorf("levelOf(false, true) = %v, want %v", got, slog.LevelWarn)
	}
	if got := levelOf(true, true); got != slog.LevelDebug {
		t.Errorf("levelOf(true, true) = %v, want %v", got, slog.LevelDebug)
	}
}

func TestLoggerStartWritesKeptRecords(t *testing.T) {
	l := NewLogger("prog", false, false)
	l.Info("kept")

	var buf bytes.Buffer
	l.start(LogOptions{}, &buf, false)
	l.Info("later")

	if got := buf.String(); !strings.HasPrefix(got, "prog [info]: kept") || !strings.Contains(got, "later") {
		t.Errorf("output = %q, want the kept record first, then the later one", got)
	}
}

func TestLoggerStartKeepsDebugLoggedBeforeDebugFlag(t *testing.T) {
	l := NewLogger("prog", false, false)
	l.Debug("early")

	var buf bytes.Buffer
	l.start(LogOptions{Debug: true}, &buf, false)

	if !strings.Contains(buf.String(), "early") {
		t.Errorf("output = %q, want the debug record logged before Start", buf.String())
	}
}

func TestLoggerStartDropsKeptRecordsBelowLevel(t *testing.T) {
	l := NewLogger("prog", false, false)
	l.Debug("early")

	var buf bytes.Buffer
	l.start(LogOptions{}, &buf, false)

	if buf.Len() != 0 {
		t.Errorf("output = %q, want none", buf.String())
	}
}

func TestLoggerStartKeepsBuildLevel(t *testing.T) {
	l := NewLogger("prog", true, false)

	var buf bytes.Buffer
	l.start(LogOptions{}, &buf, false)
	l.Debug("detail")

	if !strings.Contains(buf.String(), "detail") {
		t.Errorf("output = %q, want the debug record", buf.String())
	}
}

func TestLoggerStartFlagOverridesBuildLevel(t *testing.T) {
	l := NewLogger("prog", true, false)

	var buf bytes.Buffer
	l.start(LogOptions{Quiet: true}, &buf, false)
	l.Info("hidden")

	if buf.Len() != 0 {
		t.Errorf("output = %q, want none", buf.String())
	}
}

func TestLoggerStartJSON(t *testing.T) {
	l := NewLogger("prog", false, false)

	var buf bytes.Buffer
	l.start(LogOptions{JSON: true}, &buf, false)
	l.Info("message")

	if got := buf.String(); !strings.HasPrefix(got, "{") || !strings.Contains(got, `"message":"message"`) {
		t.Errorf("output = %q, want a JSON line", got)
	}
}
