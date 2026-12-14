package crex

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestNewJSONFormatter(t *testing.T) {
	f := NewJSONFormatter()
	if f == nil {
		t.Fatal("NewJSONFormatter() returned nil")
	}
}

func TestJSONFormatter_Write_Simple(t *testing.T) {
	f := NewJSONFormatter()
	var buf bytes.Buffer

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "test message", 0)
	rctx := &RecordContext{Record: record}

	err := f.Write(&buf, rctx)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	if result["level"] != "info" {
		t.Errorf("level = %v, want %v", result["level"], "info")
	}
	if result["message"] != "test message" {
		t.Errorf("message = %v, want %v", result["message"], "test message")
	}
}

func TestJSONFormatter_Write_Time(t *testing.T) {
	f := NewJSONFormatter()
	var buf bytes.Buffer
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	if err := f.Write(&buf, &RecordContext{Record: slog.NewRecord(at, slog.LevelInfo, "m", 0)}); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result["time"] != at.Format(time.RFC3339Nano) {
		t.Errorf("time = %v, want %v", result["time"], at.Format(time.RFC3339Nano))
	}

	buf.Reset()
	if err := f.Write(&buf, &RecordContext{Record: slog.NewRecord(time.Time{}, slog.LevelInfo, "m", 0)}); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	result = nil
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if _, ok := result["time"]; ok {
		t.Errorf("time = %v, want no time for a zero timestamp", result["time"])
	}
}

func TestJSONFormatter_Write_NonVerbose(t *testing.T) {
	f := NewJSONFormatter()
	var buf bytes.Buffer

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "message", 0)
	record.AddAttrs(slog.String("key", "value"))
	rctx := &RecordContext{Record: record}

	err := f.Write(&buf, rctx)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	// Non-verbose should only have level, message, and time
	if len(result) != 3 {
		t.Errorf("result length = %d, want 3", len(result))
	}
	if _, ok := result["key"]; ok {
		t.Error("non-verbose output contains attribute 'key'")
	}
}

func TestJSONFormatter_Write_AllLevels(t *testing.T) {
	levels := []struct {
		level slog.Level
		want  string
	}{
		{slog.LevelDebug, "debug"},
		{slog.LevelInfo, "info"},
		{slog.LevelWarn, "warn"},
		{slog.LevelError, "error"},
	}

	f := NewJSONFormatter()

	for _, tt := range levels {
		t.Run(tt.level.String(), func(t *testing.T) {
			var buf bytes.Buffer
			record := slog.NewRecord(time.Now(), tt.level, "test", 0)
			rctx := &RecordContext{Record: record}

			err := f.Write(&buf, rctx)
			if err != nil {
				t.Fatalf("Write() error = %v", err)
			}

			var result map[string]any
			if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}

			if result["level"] != tt.want {
				t.Errorf("level = %v, want %v", result["level"], tt.want)
			}
		})
	}
}

func TestJSONFormatter_Write_NewlineTerminated(t *testing.T) {
	f := NewJSONFormatter()
	var buf bytes.Buffer

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "test", 0)
	rctx := &RecordContext{Record: record}

	err := f.Write(&buf, rctx)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	got := buf.String()
	if !strings.HasSuffix(got, "\n") {
		t.Error("output does not end with newline")
	}
}

type testValuer struct {
}

func (testValuer) LogValue() slog.Value {
	return slog.GroupValue(slog.String("a", "1"))
}

func TestResolveValue(t *testing.T) {
	tests := []struct {
		name  string
		value slog.Value
		want  any
	}{
		{
			name:  "string",
			value: slog.StringValue("test"),
			want:  "test",
		},
		{
			name:  "int",
			value: slog.IntValue(42),
			want:  int64(42),
		},
		{
			name:  "bool",
			value: slog.BoolValue(true),
			want:  true,
		},
		{
			name:  "group",
			value: slog.GroupValue(slog.String("a", "1"), slog.Int("b", 2)),
			want: map[string]any{
				"a": "1",
				"b": int64(2),
			},
		},
		{
			name: "nested group",
			value: slog.GroupValue(
				slog.String("key", "value"),
				slog.Group("nested", slog.String("inner", "data")),
			),
			want: map[string]any{
				"key":    "value",
				"nested": map[string]any{"inner": "data"},
			},
		},
		{
			name:  "log valuer",
			value: slog.AnyValue(testValuer{}),
			want: map[string]any{
				"a": "1",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveValue(tt.value); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("resolveValue() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestJSONFormatter_SetVerbose(t *testing.T) {
	f := NewJSONFormatter()

	if f.Verbose {
		t.Error("default Verbose = true, want false")
	}

	f.Verbose = true
	if !f.Verbose {
		t.Error("after Verbose = true, Verbose = false")
	}

	f.Verbose = false
	if f.Verbose {
		t.Error("after Verbose = false, Verbose = true")
	}
}

func TestJSONFormatter_Write_Verbose(t *testing.T) {
	f := NewJSONFormatter()
	f.Verbose = true
	var buf bytes.Buffer

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "message", 0)
	record.AddAttrs(
		slog.String("key1", "value1"),
		slog.Int("key2", 42),
		slog.Bool("key3", true),
	)
	rctx := &RecordContext{Record: record}

	err := f.Write(&buf, rctx)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	if result["key1"] != "value1" {
		t.Errorf("key1 = %v, want value1", result["key1"])
	}
	if result["key2"] != float64(42) {
		t.Errorf("key2 = %v, want 42", result["key2"])
	}
	if result["key3"] != true {
		t.Errorf("key3 = %v, want true", result["key3"])
	}
}

func TestJSONFormatter_Write_VerboseWithGroups(t *testing.T) {
	f := NewJSONFormatter()
	f.Verbose = true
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

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	groups, ok := result["groups"].([]any)
	if !ok {
		t.Fatal("groups field missing or not an array")
	}
	if len(groups) != 2 {
		t.Errorf("groups length = %d, want 2", len(groups))
	}
	if groups[0] != "group1" || groups[1] != "group2" {
		t.Errorf("groups = %v, want [group1 group2]", groups)
	}
}

func TestJSONFormatter_Write_VerboseWithNestedGroups(t *testing.T) {
	f := NewJSONFormatter()
	f.Verbose = true
	var buf bytes.Buffer

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "message", 0)
	record.AddAttrs(
		slog.String("key", "value"),
		slog.Group("outer",
			slog.String("a", "1"),
			slog.Group("inner",
				slog.String("b", "2"),
			),
		),
	)
	rctx := &RecordContext{Record: record}

	err := f.Write(&buf, rctx)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	outer, ok := result["outer"].(map[string]any)
	if !ok {
		t.Fatal("outer is not a map")
	}
	if outer["a"] != "1" {
		t.Errorf("outer[a] = %v, want 1", outer["a"])
	}

	inner, ok := outer["inner"].(map[string]any)
	if !ok {
		t.Fatal("inner is not a map")
	}
	if inner["b"] != "2" {
		t.Errorf("inner[b] = %v, want 2", inner["b"])
	}
}

func TestJSONFormatter_Write_InvalidJSON(t *testing.T) {
	f := NewJSONFormatter()
	var buf bytes.Buffer

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "test", 0)
	record.AddAttrs(
		slog.String("string", "value"),
		slog.Int("int", 123),
		slog.Float64("float", 1.23),
		slog.Bool("bool", true),
		slog.Duration("duration", 5*time.Second),
	)
	rctx := &RecordContext{Record: record}

	err := f.Write(&buf, rctx)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\nOutput: %s", err, buf.String())
	}
}
