package crex

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestNewPrettyFormatter(t *testing.T) {
	f := NewPrettyFormatter(true)

	if !f.UseColor {
		t.Error("UseColor = false, want true")
	}
	if f.Verbose {
		t.Error("Verbose() = true, want false (default)")
	}
}

func TestPrettyFormatter_SetVerbose(t *testing.T) {
	f := NewPrettyFormatter(false)
	f.Verbose = true

	if !f.Verbose {
		t.Error("Verbose = false after setting true")
	}
}

func TestPrettyFormatter_Write_Simple(t *testing.T) {
	f := NewPrettyFormatter(false)
	var buf bytes.Buffer

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "test message", 0)
	rctx := &RecordContext{Record: record}

	err := f.Write(&buf, rctx)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	got := buf.String()
	if !strings.Contains(got, "[info]") {
		t.Errorf("output missing level: %q", got)
	}
	if !strings.Contains(got, "test message") {
		t.Errorf("output missing message: %q", got)
	}
	if !strings.HasSuffix(got, "\n") {
		t.Error("output does not end with newline")
	}
}

func TestPrettyFormatter_Write_WithColor(t *testing.T) {
	f := NewPrettyFormatter(true)
	var buf bytes.Buffer

	record := slog.NewRecord(time.Now(), slog.LevelError, "error occurred", 0)
	rctx := &RecordContext{Record: record}

	err := f.Write(&buf, rctx)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	got := buf.String()
	if !strings.Contains(got, "\033[") {
		t.Error("output missing ANSI color codes")
	}
	if !strings.Contains(got, colorReset) {
		t.Error("output missing color reset")
	}
}

func TestPrettyFormatter_Write_WithGroups(t *testing.T) {
	f := NewPrettyFormatter(false)
	var buf bytes.Buffer

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "message", 0)
	rctx := &RecordContext{
		Record: record,
		Groups: []string{"group1", "group2"},
	}

	err := f.Write(&buf, rctx)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	got := buf.String()
	if !strings.HasPrefix(got, "group1.group2") {
		t.Errorf("output missing groups: %q", got)
	}
}

func TestPrettyFormatter_Write_WithAttributes_NonVerbose(t *testing.T) {
	f := NewPrettyFormatter(false)
	f.Verbose = false
	var buf bytes.Buffer

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "message", 0)
	record.AddAttrs(slog.String("key", "value"))
	rctx := &RecordContext{Record: record}

	err := f.Write(&buf, rctx)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	got := buf.String()
	if strings.Contains(got, "key") {
		t.Errorf("non-verbose output contains attribute: %q", got)
	}
}

func TestPrettyFormatter_Write_WithAttributes_Verbose(t *testing.T) {
	f := NewPrettyFormatter(false)
	f.Verbose = true
	var buf bytes.Buffer

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "message", 0)
	record.AddAttrs(slog.String("key", "value"))
	rctx := &RecordContext{Record: record}

	err := f.Write(&buf, rctx)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	got := buf.String()
	if value, _ := fieldOf(got, "key"); value != "value" {
		t.Errorf("verbose output = %q, want the attribute as a field", got)
	}
}

func TestPrettyFormatter_Write_CrexError(t *testing.T) {
	f := NewPrettyFormatter(false)
	var buf bytes.Buffer

	crexErr := Fail(nil).
		Description("operation failed").
		Reason("invalid input").
		Blame(BlameUser).
		Err().(*Error)
	record := slog.NewRecord(time.Now(), slog.LevelError, "task failed", 0)
	record.AddAttrs(slog.Any("error", crexErr))
	rctx := &RecordContext{Record: record}

	err := f.Write(&buf, rctx)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	got := buf.String()
	if !strings.Contains(got, "task failed") {
		t.Errorf("output missing message: %q", got)
	}
	if !strings.Contains(got, ": invalid input") {
		t.Errorf("output missing reason: %q", got)
	}
}

func TestPrettyFormatter_Write_CrexError_WithRecovery(t *testing.T) {
	f := NewPrettyFormatter(false)
	var buf bytes.Buffer

	crexErr := Fail(nil).
		Description("operation failed").
		Reason("invalid type").
		Blame(BlameUser).
		Recovery("Use widget or service").
		Err().(*Error)

	record := slog.NewRecord(time.Now(), slog.LevelError, "build failed", 0)
	record.AddAttrs(slog.Any("error", crexErr))
	rctx := &RecordContext{Record: record}

	err := f.Write(&buf, rctx)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	got := buf.String()
	if !strings.Contains(got, ": invalid type") {
		t.Errorf("output missing reason: %q", got)
	}
	if !strings.Contains(got, ". Use widget or service") {
		t.Errorf("output missing recovery: %q", got)
	}
}

func writeError(t *testing.T, f *PrettyFormatter, err error) string {
	t.Helper()
	record := slog.NewRecord(time.Now(), slog.LevelError, "task failed", 0)
	record.AddAttrs(slog.Any("error", err))
	return writeRecord(t, f, record)
}

func writeRecord(t *testing.T, f *PrettyFormatter, record slog.Record) string {
	t.Helper()
	var buf bytes.Buffer
	if err := f.Write(&buf, &RecordContext{Record: record}); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	return buf.String()
}

func fieldOf(out, key string) (string, bool) {
	for _, line := range strings.Split(out, "\n") {
		if value, ok := strings.CutPrefix(line, fmt.Sprintf("%s%s:", fieldIndent, key)); ok {
			return strings.TrimSpace(value), true
		}
	}
	return "", false
}

func verbose() *PrettyFormatter {
	f := NewPrettyFormatter(false)
	f.Verbose = true
	return f
}

func TestPrettyFormatter_Write_SystemErrorShowsCause(t *testing.T) {
	err := From(io.ErrShortWrite).
		Description("cannot save").
		Reason("the disk could not be written").
		Blame(BlameSystem).
		Err()

	got := writeError(t, NewPrettyFormatter(false), err)

	if !strings.Contains(got, "\n  cause: short write") {
		t.Errorf("output = %q, want the cause on its own line", got)
	}
}

func TestPrettyFormatter_Write_UserErrorHidesCause(t *testing.T) {
	err := From(io.ErrShortWrite).
		Description("cannot save").
		Reason("the name is invalid").
		Blame(BlameUser).
		Err()

	got := writeError(t, NewPrettyFormatter(false), err)

	if strings.Contains(got, "cause") {
		t.Errorf("output = %q, want no cause", got)
	}
}

func TestPrettyFormatter_Write_UnknownBlameShowsCause(t *testing.T) {
	err := From(io.ErrShortWrite).
		Description("cannot save").
		Reason("the disk could not be written").
		Err()

	got := writeError(t, NewPrettyFormatter(false), err)

	if !strings.Contains(got, "\n  cause: short write") {
		t.Errorf("output = %q, want the cause on its own line", got)
	}
}

func TestPrettyFormatter_Write_CrexError_Verbose(t *testing.T) {
	f := NewPrettyFormatter(false)
	f.Verbose = true
	var buf bytes.Buffer

	crexErr := Fail(nil).
		Description("network error").
		Reason("connection timeout").
		Blame(BlameSystem).
		Detail("host", "example.com").
		Err().(*Error)

	record := slog.NewRecord(time.Now(), slog.LevelError, "request failed", 0)
	record.AddAttrs(slog.Any("error", crexErr))
	rctx := &RecordContext{Record: record}

	err := f.Write(&buf, rctx)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	got := buf.String()
	if value, _ := fieldOf(got, attrBlame); value != "system" {
		t.Errorf("verbose output = %q, want the blame as a field", got)
	}
	if value, _ := fieldOf(got, "host"); value != "example.com" {
		t.Errorf("verbose output = %q, want the detail as a field", got)
	}
}

func TestPrettyFormatter_Write_VerboseAlignsValues(t *testing.T) {
	record := slog.NewRecord(time.Now(), slog.LevelInfo, "request served", 0)
	record.AddAttrs(slog.String("host", "localhost"), slog.String("request_id", "7f3a"))

	got := writeRecord(t, verbose(), record)

	want := "[info]: request served\n  host:       localhost\n  request_id: 7f3a\n"
	if got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

func TestPrettyFormatter_Write_VerboseFlattensGroups(t *testing.T) {
	record := slog.NewRecord(time.Now(), slog.LevelInfo, "request served", 0)
	record.AddAttrs(slog.Group("request", slog.String("method", "GET")))

	got := writeRecord(t, verbose(), record)

	if value, _ := fieldOf(got, "request.method"); value != "GET" {
		t.Errorf("output = %q, want the group member under a dotted key", got)
	}
}

func TestPrettyFormatter_Write_VerboseErrorFieldsInOrder(t *testing.T) {
	err := From(io.ErrShortWrite).
		Description("cannot save").
		Reason("the disk could not be written").
		Blame(BlameSystem).
		Transient().
		Detail("path", "/etc/app.yaml").
		Err()

	got := writeError(t, verbose(), err)

	last := -1
	for _, key := range []string{attrDescription, attrCause, "path", attrBlame, attrTransient, attrOrigin} {
		at := strings.Index(got, fmt.Sprintf("\n%s%s:", fieldIndent, key))
		if at <= last {
			t.Fatalf("output = %q, want field %s after the one before it", got, key)
		}
		last = at
	}
}

func TestPrettyFormatter_Write_VerboseLeavesOutDescriptionOfMessage(t *testing.T) {
	err := Fail(nil).
		Description("task failed").
		Reason("the disk is full").
		Err()

	got := writeError(t, verbose(), err)

	if _, ok := fieldOf(got, attrDescription); ok {
		t.Errorf("output = %q, want no description, since the message says it", got)
	}
}

func TestPrettyFormatter_Write_LongValueKeepsAlignment(t *testing.T) {
	record := slog.NewRecord(time.Now(), slog.LevelInfo, "build done", 0)
	record.AddAttrs(slog.String("note", "first\nsecond"))

	got := writeRecord(t, verbose(), record)

	if !strings.Contains(got, "\n  note: first\n        second\n") {
		t.Errorf("output = %q, want the second line under the first", got)
	}
}

func TestPrettyFormatter_Write_ColorFadesKeys(t *testing.T) {
	f := NewPrettyFormatter(true)
	f.Verbose = true
	record := slog.NewRecord(time.Now(), slog.LevelInfo, "server started", 0)
	record.AddAttrs(slog.String("host", "localhost"))

	got := writeRecord(t, f, record)

	if !strings.Contains(got, fmt.Sprintf("%shost:%s", colorFaint, colorReset)) {
		t.Errorf("output = %q, want the key faded", got)
	}
}

func TestFormatValue(t *testing.T) {
	tests := []struct {
		name  string
		value slog.Value
		want  string
	}{
		{
			name:  "string",
			value: slog.StringValue("test"),
			want:  "test",
		},
		{
			name:  "int",
			value: slog.IntValue(42),
			want:  "42",
		},
		{
			name:  "duration",
			value: slog.DurationValue(5 * time.Second),
			want:  "5s",
		},
		{
			name:  "time",
			value: slog.TimeValue(time.Date(2024, 1, 1, 15, 4, 5, 0, time.UTC)),
			want:  "15:04:05",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatValue(tt.value)
			if got != tt.want {
				t.Errorf("formatValue() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAsCrexError(t *testing.T) {
	t.Run("valid crex error", func(t *testing.T) {
		crexErr := Fail(nil).
			Description("test").
			Reason("reason").
			Blame(BlameUser).
			Err()
		val := crexErr.(*Error).LogValue()

		errMap, ok := asCrexError(val)
		if !ok {
			t.Error("asCrexError() = false, want true")
		}
		if errMap == nil {
			t.Fatal("asCrexError() returned nil map")
		}

		if _, hasBlame := errMap["blame"]; !hasBlame {
			t.Error("error map missing 'blame' key")
		}
		if _, hasDesc := errMap["description"]; !hasDesc {
			t.Error("error map missing 'description' key")
		}
	})

	t.Run("non-group value", func(t *testing.T) {
		val := slog.StringValue("test")
		_, ok := asCrexError(val)
		if ok {
			t.Error("asCrexError() = true for non-group, want false")
		}
	})

	t.Run("group without required keys", func(t *testing.T) {
		val := slog.GroupValue(
			slog.String("other", "value"),
		)
		_, ok := asCrexError(val)
		if ok {
			t.Error("asCrexError() = true for incomplete group, want false")
		}
	})
}

func TestLevelColor(t *testing.T) {
	tests := []struct {
		level slog.Level
		want  string
	}{
		{slog.LevelDebug, "\033[37m"},
		{slog.LevelInfo, "\033[32m"},
		{slog.LevelWarn, "\033[33m"},
		{slog.LevelError, "\033[31m"},
	}

	for _, tt := range tests {
		t.Run(tt.level.String(), func(t *testing.T) {
			got := levelColor(tt.level)
			if got != tt.want {
				t.Errorf("levelColor() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPrettyFormatter_LogLevels(t *testing.T) {
	levels := []slog.Level{
		slog.LevelDebug,
		slog.LevelInfo,
		slog.LevelWarn,
		slog.LevelError,
	}

	f := NewPrettyFormatter(false)

	for _, level := range levels {
		t.Run(level.String(), func(t *testing.T) {
			var buf bytes.Buffer
			record := slog.NewRecord(time.Now(), level, "test", 0)
			rctx := &RecordContext{Record: record}

			err := f.Write(&buf, rctx)
			if err != nil {
				t.Fatalf("Write() error = %v", err)
			}

			got := buf.String()
			levelStr := fmt.Sprintf("[%s]", strings.ToLower(level.String()))
			if !strings.Contains(got, levelStr) {
				t.Errorf("output missing level string %q: %q", levelStr, got)
			}
		})
	}
}
