package crex

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

func writingHandler(level slog.Leveler) Handler {
	return NewHandler(level).SetFormatter(NewJSONFormatter())
}

func TestNewHandler(t *testing.T) {
	h := NewHandler(nil)

	if h == nil {
		t.Fatal("NewHandler() returned nil")
	}

	h.SetFormatter(NewJSONFormatter())
	if !h.Enabled(context.Background(), slog.LevelInfo) || h.Enabled(context.Background(), slog.LevelDebug) {
		t.Error("NewHandler(nil) level is not info")
	}

	// Verify default stream is os.Stderr (can't test exact value but can verify it's not nil)
	if h.Stream() == nil {
		t.Error("Stream() is nil, want non-nil default")
	}
}

func TestNewHandler_Level(t *testing.T) {
	h := writingHandler(slog.LevelWarn)

	if h.Enabled(context.Background(), slog.LevelInfo) {
		t.Error("Enabled(info) = true, want false at warn")
	}
	if !h.Enabled(context.Background(), slog.LevelWarn) {
		t.Error("Enabled(warn) = false, want true at warn")
	}
}

func TestNewHandler_LevelVar(t *testing.T) {
	var level slog.LevelVar
	h := writingHandler(&level)

	level.Set(slog.LevelDebug)

	if !h.Enabled(context.Background(), slog.LevelDebug) {
		t.Error("Enabled(debug) = false, want true after the level var changed")
	}
}

func TestHandler_SetStream(t *testing.T) {
	h := NewHandler(nil)
	var buf bytes.Buffer

	result := h.SetStream(&buf)

	if result != h {
		t.Error("SetStream() did not return the handler for chaining")
	}

	if h.Stream() != &buf {
		t.Error("Stream() is not the set buffer")
	}
}

func TestHandler_SetFormatter(t *testing.T) {
	h := NewHandler(nil)
	formatter := NewPrettyFormatter(false)

	result := h.SetFormatter(formatter)

	if result != h {
		t.Error("SetFormatter() did not return the handler for chaining")
	}

	if h.Formatter() != formatter {
		t.Error("Formatter() is not the set formatter")
	}
}

func TestHandler_Enabled(t *testing.T) {
	tests := []struct {
		name         string
		handlerLevel slog.Level
		recordLevel  slog.Level
		want         bool
	}{
		{"debug handler, debug record", slog.LevelDebug, slog.LevelDebug, true},
		{"debug handler, info record", slog.LevelDebug, slog.LevelInfo, true},
		{"info handler, debug record", slog.LevelInfo, slog.LevelDebug, false},
		{"info handler, info record", slog.LevelInfo, slog.LevelInfo, true},
		{"warn handler, info record", slog.LevelWarn, slog.LevelInfo, false},
		{"warn handler, error record", slog.LevelWarn, slog.LevelError, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := writingHandler(tt.handlerLevel)

			got := h.Enabled(context.Background(), tt.recordLevel)
			if got != tt.want {
				t.Errorf("Enabled() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestHandler_EnabledWhileBuffering(t *testing.T) {
	h := NewHandler(slog.LevelWarn)
	if !h.Enabled(context.Background(), slog.LevelDebug) {
		t.Error("Enabled(debug) = false, want true while buffering")
	}
}

func TestHandler_FlushDropsBufferedBelowLevel(t *testing.T) {
	var level slog.LevelVar
	h := NewHandler(&level)
	logger := slog.New(h)
	logger.Debug("dropped")
	logger.Info("kept")

	level.Set(slog.LevelInfo)
	var buf bytes.Buffer
	h.SetStream(&buf).SetFormatter(NewPrettyFormatter(false))
	if _, err := h.Flush(); err != nil {
		t.Fatalf("Flush() = %v, want nil", err)
	}

	if got := buf.String(); strings.Contains(got, "dropped") || !strings.Contains(got, "kept") {
		t.Errorf("output = %q, want only the info record", got)
	}
}

func TestHandler_FlushKeepsBufferedDebug(t *testing.T) {
	var level slog.LevelVar
	h := NewHandler(&level)
	slog.New(h).Debug("early")

	level.Set(slog.LevelDebug)
	var buf bytes.Buffer
	h.SetStream(&buf).SetFormatter(NewPrettyFormatter(false))
	if _, err := h.Flush(); err != nil {
		t.Fatalf("Flush() = %v, want nil", err)
	}

	if !strings.Contains(buf.String(), "early") {
		t.Errorf("output = %q, want the debug record", buf.String())
	}
}

func TestHandler_Handle(t *testing.T) {
	var buf bytes.Buffer
	h := NewHandler(nil).
		SetStream(&buf).
		SetFormatter(NewPrettyFormatter(false))

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "test message", 0)
	err := h.Handle(context.Background(), record)
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}

	if buf.Len() == 0 {
		t.Error("Handle() did not write to buffer")
	}

	output := buf.String()
	if !strings.Contains(output, "test message") {
		t.Errorf("output does not contain message: %s", output)
	}
}

func TestHandler_HandleBuffering(t *testing.T) {
	var buf bytes.Buffer
	h := NewHandler(nil).SetStream(&buf)
	// No formatter set - should buffer

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "test message", 0)
	err := h.Handle(context.Background(), record)
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}

	if buf.Len() > 0 {
		t.Error("Handle() wrote to buffer before formatter was set")
	}

	h.SetFormatter(NewPrettyFormatter(false))
	flushed, err := h.Flush()
	if err != nil {
		t.Fatalf("Flush() error = %v", err)
	}

	if !flushed {
		t.Error("Flush() returned false, want true")
	}

	if buf.Len() == 0 {
		t.Error("Flush() did not write buffered records")
	}

	output := buf.String()
	if !strings.Contains(output, "test message") {
		t.Errorf("output does not contain message: %s", output)
	}
}

func TestHandler_FlushMultiple(t *testing.T) {
	var buf bytes.Buffer
	h := NewHandler(nil).SetStream(&buf)
	// No formatter - buffer records

	for i := 0; i < 3; i++ {
		record := slog.NewRecord(time.Now(), slog.LevelInfo, "test", 0)
		if err := h.Handle(context.Background(), record); err != nil {
			t.Fatalf("Handle() error = %v", err)
		}
	}

	h.SetFormatter(NewPrettyFormatter(false))
	flushed, err := h.Flush()
	if err != nil {
		t.Fatalf("Flush() error = %v", err)
	}

	if !flushed {
		t.Error("Flush() returned false, want true")
	}

	output := buf.String()
	count := strings.Count(output, "test")
	if count != 3 {
		t.Errorf("output contains %d occurrences of 'test', want 3", count)
	}
}

func TestHandler_FlushEmpty(t *testing.T) {
	var buf bytes.Buffer
	h := NewHandler(nil).
		SetStream(&buf).
		SetFormatter(NewPrettyFormatter(false))

	flushed, err := h.Flush()
	if err != nil {
		t.Fatalf("Flush() error = %v", err)
	}

	if !flushed {
		t.Error("Flush() returned false, want true (formatter is set)")
	}

	if buf.Len() > 0 {
		t.Error("Flush() wrote to buffer with no records")
	}
}

func TestHandler_FlushNoFormatter(t *testing.T) {
	var buf bytes.Buffer
	h := NewHandler(nil).SetStream(&buf)
	// No formatter set

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "test", 0)
	if err := h.Handle(context.Background(), record); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}

	flushed, err := h.Flush()
	if err != nil {
		t.Fatalf("Flush() error = %v", err)
	}

	if flushed {
		t.Error("Flush() returned true without formatter, want false")
	}

	if buf.Len() > 0 {
		t.Error("Flush() wrote to buffer without formatter")
	}
}

func TestHandler_WithAttrs(t *testing.T) {
	var buf bytes.Buffer
	formatter := NewPrettyFormatter(false)
	formatter.Verbose = true

	h := NewHandler(nil).
		SetStream(&buf).
		SetFormatter(formatter)

	attrs := []slog.Attr{
		slog.String("key1", "value1"),
		slog.Int("key2", 42),
	}

	h2 := h.WithAttrs(attrs)

	if h2 == h {
		t.Error("WithAttrs() returned the same handler instance")
	}

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "test", 0)
	if err := h2.Handle(context.Background(), record); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "key1") {
		t.Error("output does not contain key1 attribute")
	}
}

func TestHandler_WithGroup(t *testing.T) {
	var buf bytes.Buffer
	formatter := NewPrettyFormatter(false)
	formatter.Verbose = true

	h := NewHandler(nil).
		SetStream(&buf).
		SetFormatter(formatter)

	h2 := h.WithGroup("group1")

	if h2 == h {
		t.Error("WithGroup() returned the same handler instance")
	}

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "test", 0)
	if err := h2.Handle(context.Background(), record); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "group1") {
		t.Error("output does not contain group1")
	}
}

func TestHandler_WithGroup_Empty(t *testing.T) {
	h := NewHandler(nil)

	// Empty group names should be ignored
	h2 := h.WithGroup("")

	// Should return a handler (possibly the same or a new one)
	if h2 == nil {
		t.Error("WithGroup(\"\") returned nil")
	}
}

func TestHandler_WithGroup_Nested(t *testing.T) {
	var buf bytes.Buffer
	formatter := NewPrettyFormatter(false)
	formatter.Verbose = true

	h := NewHandler(nil).
		SetStream(&buf).
		SetFormatter(formatter)

	h2 := h.WithGroup("group1")
	h3 := h2.WithGroup("group2")

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "test", 0)
	if err := h3.Handle(context.Background(), record); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "group1") {
		t.Error("output does not contain group1")
	}
	if !strings.Contains(output, "group2") {
		t.Error("output does not contain group2")
	}
}

func TestHandler_ConcurrentHandle(t *testing.T) {
	var buf bytes.Buffer
	h := NewHandler(nil).
		SetStream(&buf).
		SetFormatter(NewPrettyFormatter(false))

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			record := slog.NewRecord(time.Now(), slog.LevelInfo, "test", 0)
			record.AddAttrs(slog.Int("n", n))
			if err := h.Handle(context.Background(), record); err != nil {
				t.Errorf("Handle() error = %v", err)
			}
		}(i)
	}
	wg.Wait()

	output := buf.String()
	count := strings.Count(output, "test")
	if count != 10 {
		t.Errorf("output contains %d records, want 10", count)
	}
}

func TestHandler_ConcurrentFlush(t *testing.T) {
	var buf bytes.Buffer
	h := NewHandler(nil).SetStream(&buf)

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "test", 0)
	if err := h.Handle(context.Background(), record); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}

	h.SetFormatter(NewPrettyFormatter(false))

	// Multiple concurrent flushes should be safe
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.Flush()
		}()
	}
	wg.Wait()

	if buf.Len() == 0 {
		t.Error("no output after concurrent flushes")
	}
}

func TestHandler_LevelFiltering(t *testing.T) {
	var buf bytes.Buffer
	h := NewHandler(slog.LevelWarn).
		SetStream(&buf).
		SetFormatter(NewPrettyFormatter(false))

	record1 := slog.NewRecord(time.Now(), slog.LevelDebug, "debug", 0)
	if h.Enabled(context.Background(), record1.Level) {
		t.Error("Debug level is enabled when level is Warn")
	}
	// Don't call Handle for disabled levels

	record2 := slog.NewRecord(time.Now(), slog.LevelInfo, "info", 0)
	if h.Enabled(context.Background(), record2.Level) {
		t.Error("Info level is enabled when level is Warn")
	}

	record3 := slog.NewRecord(time.Now(), slog.LevelWarn, "warn", 0)
	if !h.Enabled(context.Background(), record3.Level) {
		t.Error("Warn level is not enabled when level is Warn")
	}
	if err := h.Handle(context.Background(), record3); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}

	output := buf.String()
	if strings.Contains(output, "debug") {
		t.Error("output contains debug message (should not be present)")
	}
	if strings.Contains(output, "info") {
		t.Error("output contains info message (should not be present)")
	}
	if !strings.Contains(output, "warn") {
		t.Error("output does not contain warn message")
	}
}
