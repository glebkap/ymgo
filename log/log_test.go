package log

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
)

// --- AC-81: NopLogger does not panic and produces no output ---
func TestNopLogger(t *testing.T) {
	var l NopLogger
	l.Debug("test")
	l.Info("test")
	l.Warning("test")
	l.Error("test")

	child := l.WithFields(Fields{"key": "value"})
	if child == nil {
		t.Fatal("WithFields returned nil")
	}
	child.Info("should not panic")
}

// --- AC-81: NopLogger WithFields returns NopLogger ---
func TestNopLogger_WithFields_ReturnsSelf(t *testing.T) {
	var l NopLogger
	child := l.WithFields(Fields{"a": "b"})
	_, ok := child.(NopLogger)
	if !ok {
		t.Fatalf("expected NopLogger, got %T", child)
	}
}

// --- AC-81: NopLogger satisfies Logger interface ---
func TestNopLogger_InterfaceCompliance(t *testing.T) {
	var _ Logger = NopLogger{}
	var _ Logger = &NopLogger{}
}

// --- AC-82: WriterLogger satisfies Logger interface ---
func TestWriterLogger_InterfaceCompliance(t *testing.T) {
	var buf bytes.Buffer
	var _ Logger = NewWriterLogger(&buf, INFO)
}

// --- AC-79: Level constants ---
func TestLevel_Constants(t *testing.T) {
	if DEBUG != "debug" {
		t.Errorf("expected DEBUG='debug', got %s", DEBUG)
	}
	if INFO != "info" {
		t.Errorf("expected INFO='info', got %s", INFO)
	}
	if WARNING != "warning" {
		t.Errorf("expected WARNING='warning', got %s", WARNING)
	}
	if ERROR != "error" {
		t.Errorf("expected ERROR='error', got %s", ERROR)
	}
}

// --- AC-82: WriterLogger level filtering ---
func TestWriterLogger_Levels(t *testing.T) {
	var buf bytes.Buffer
	l := NewWriterLogger(&buf, WARNING)

	l.Debug("debug msg")
	l.Info("info msg")
	if buf.Len() != 0 {
		t.Fatalf("expected no output for DEBUG/INFO at WARNING level, got: %s", buf.String())
	}

	l.Warning("warn msg")
	if !strings.Contains(buf.String(), "warn msg") {
		t.Fatalf("expected warning message in output, got: %s", buf.String())
	}
	buf.Reset()

	l.Error("error msg")
	if !strings.Contains(buf.String(), "error msg") {
		t.Fatalf("expected error message in output, got: %s", buf.String())
	}
}

// --- AC-82: All levels at DEBUG ---
func TestWriterLogger_AllLevelsAtDebug(t *testing.T) {
	var buf bytes.Buffer
	l := NewWriterLogger(&buf, DEBUG)

	l.Debug("d")
	l.Info("i")
	l.Warning("w")
	l.Error("e")

	out := buf.String()
	for _, msg := range []string{"d", "i", "w", "e"} {
		if !strings.Contains(out, msg) {
			t.Errorf("expected message %q in output, got: %s", msg, out)
		}
	}
}

// --- AC-82: ERROR level only shows errors ---
func TestWriterLogger_ErrorLevelOnly(t *testing.T) {
	var buf bytes.Buffer
	l := NewWriterLogger(&buf, ERROR)

	l.Debug("d")
	l.Info("i")
	l.Warning("w")
	if buf.Len() != 0 {
		t.Fatalf("expected no output at ERROR level for debug/info/warning, got: %s", buf.String())
	}

	l.Error("e")
	if !strings.Contains(buf.String(), "e") {
		t.Fatalf("expected error output, got: %s", buf.String())
	}
}

// --- AC-77: Logger methods accept Fields ---
func TestWriterLogger_Fields(t *testing.T) {
	var buf bytes.Buffer
	l := NewWriterLogger(&buf, DEBUG)
	l.Info("hello", Fields{"foo": "bar"})

	out := buf.String()
	if !strings.Contains(out, `"foo"`) || !strings.Contains(out, `"bar"`) {
		t.Fatalf("expected fields in output, got: %s", out)
	}
}

// --- AC-77: Multiple fields ---
func TestWriterLogger_MultipleFields(t *testing.T) {
	var buf bytes.Buffer
	l := NewWriterLogger(&buf, DEBUG)
	l.Info("test", Fields{"a": "1"}, Fields{"b": "2"})

	out := buf.String()
	if !strings.Contains(out, `"a"`) || !strings.Contains(out, `"b"`) {
		t.Fatalf("expected both fields in output, got: %s", out)
	}
}

// --- AC-80: WithFields returns new logger with inherited fields ---
func TestWriterLogger_WithFields(t *testing.T) {
	var buf bytes.Buffer
	l := NewWriterLogger(&buf, DEBUG)
	child := l.WithFields(Fields{"component": "test"})

	child.Info("hello")
	out := buf.String()
	if !strings.Contains(out, `"component"`) || !strings.Contains(out, `"test"`) {
		t.Fatalf("expected inherited fields in output, got: %s", out)
	}
}

// --- AC-80: WithFields chains ---
func TestWriterLogger_WithFields_Chained(t *testing.T) {
	var buf bytes.Buffer
	l := NewWriterLogger(&buf, DEBUG)
	child1 := l.WithFields(Fields{"a": "1"})
	child2 := child1.WithFields(Fields{"b": "2"})

	child2.Info("chained")
	out := buf.String()
	if !strings.Contains(out, `"a"`) || !strings.Contains(out, `"b"`) {
		t.Fatalf("expected both inherited fields in output, got: %s", out)
	}
}

// --- AC-80: WithFields does not mutate parent ---
func TestWriterLogger_WithFields_DoesNotMutateParent(t *testing.T) {
	var buf1, buf2 bytes.Buffer
	parent := NewWriterLogger(&buf1, DEBUG)
	child := parent.WithFields(Fields{"child_only": "yes"})

	parent.Info("parent msg")
	out1 := buf1.String()
	if strings.Contains(out1, "child_only") {
		t.Fatalf("parent should not have child fields, got: %s", out1)
	}

	// Use separate buffer for child to avoid interference
	_ = child
	buf2.Reset()
}

// --- AC-82: Nil writer defaults to stdout ---
func TestWriterLogger_NilWriter(t *testing.T) {
	l := NewWriterLogger(nil, "")
	l.Info("test") // Should not panic
}

// --- AC-82: Default level is INFO ---
func TestWriterLogger_DefaultLevel(t *testing.T) {
	var buf bytes.Buffer
	l := NewWriterLogger(&buf, "")
	l.Debug("debug")
	if buf.Len() != 0 {
		t.Fatalf("expected no debug output at default INFO level, got: %s", buf.String())
	}
	l.Info("info")
	if buf.Len() == 0 {
		t.Fatal("expected info output at default INFO level")
	}
}

// --- AC-82: Output format is JSON-like ---
func TestWriterLogger_OutputFormat(t *testing.T) {
	var buf bytes.Buffer
	l := NewWriterLogger(&buf, DEBUG)
	l.Info("test message", Fields{"key": "value"})
	out := buf.String()
	// Verify JSON-like structure
	if !strings.Contains(out, `"time":`) {
		t.Errorf("expected time field, got: %s", out)
	}
	if !strings.Contains(out, `"level":"info"`) {
		t.Errorf("expected level field, got: %s", out)
	}
	if !strings.Contains(out, `"msg":"test message"`) {
		t.Errorf("expected msg field, got: %s", out)
	}
	if !strings.HasSuffix(strings.TrimSpace(out), "}") {
		t.Errorf("expected JSON-like output ending with }, got: %s", out)
	}
}

// --- AC-82: WriterLogger is safe for concurrent use ---
func TestWriterLogger_Concurrent(t *testing.T) {
	var buf bytes.Buffer
	l := NewWriterLogger(&buf, DEBUG)

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			l.Info("concurrent", Fields{"goroutine": i})
		}(i)
	}
	wg.Wait()

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 10 {
		t.Errorf("expected 10 lines, got %d", len(lines))
	}
}

// --- AC-78: Fields is map[string]any ---
func TestFields_Type(t *testing.T) {
	f := Fields{"key": "value", "num": 42, "flag": true}
	if f["key"] != "value" {
		t.Error("expected key=value")
	}
	if f["num"] != 42 {
		t.Error("expected num=42")
	}
	if f["flag"] != true {
		t.Error("expected flag=true")
	}
}

// --- Helper: Err function ---
func TestErr(t *testing.T) {
	e := errors.New("test error")
	f := Err(e)
	if f["err"] != e {
		t.Fatal("expected 'err' key with error")
	}

	f2 := Err(nil)
	if _, ok := f2["err"]; !ok {
		t.Fatal("expected 'err' key in Fields")
	}
}

// --- Helper: Component function ---
func TestComponent(t *testing.T) {
	f := Component("mycomp")
	if f["component"] != "mycomp" {
		t.Fatalf("expected component=mycomp, got %v", f["component"])
	}
}

// --- AC-19, AC-20: escapeJSON handles control characters ---
func TestEscapeJSON_ControlCharacters(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"null_byte", "\x00", `\u0000`},
		{"soh", "\x01", `\u0001`},
		{"unit_sep", "\x1f", `\u001f`},
		{"tab", "\t", `\t`},
		{"newline", "\n", `\n`},
		{"carriage_return", "\r", `\r`},
		{"backslash", `\`, `\\`},
		{"quote", `"`, `\"`},
		{"normal", "hello", "hello"},
		{"mixed", "a\x00b\nc", `a\u0000b\nc`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := escapeJSON(tt.input)
			if got != tt.want {
				t.Errorf("escapeJSON(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// --- AC-20: WriterLogger with control characters produces valid JSON ---
func TestWriterLogger_ControlCharsInMessage(t *testing.T) {
	var buf bytes.Buffer
	l := NewWriterLogger(&buf, DEBUG)
	// Log a message with various control characters
	l.Info("msg with \x00null \x01soh \x1fus", Fields{"key": "val\x00ue"})
	out := buf.Bytes()
	// The output should be valid JSON
	if !json.Valid(out) {
		t.Errorf("expected valid JSON output, got: %s", string(out))
	}
}

// --- AC-82: Escaping special characters in log output ---
func TestWriterLogger_EscapesSpecialChars(t *testing.T) {
	var buf bytes.Buffer
	l := NewWriterLogger(&buf, DEBUG)
	l.Info("msg with \"quotes\" and\nnewline")
	out := buf.String()
	if strings.Contains(out, "\n\"") {
		// Just verify it didn't corrupt output - the escapeJSON should handle it
	}
	// Basic check: output is still a single logical line (escaping works)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 1 {
		t.Errorf("expected single line output (newlines escaped), got %d lines", len(lines))
	}
}
