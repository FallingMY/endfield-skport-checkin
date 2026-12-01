package logger

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("The handle is invalid")
}

func TestFaultTolerantWriterIgnoresStderrError(t *testing.T) {
	var buf bytes.Buffer
	w := faultTolerantWriter{file: &buf, stderr: failingWriter{}}
	l := slog.New(slog.NewTextHandler(w, nil))
	l.Error("skport check failed", "http_status", 404)

	got := buf.String()
	if !strings.Contains(got, "skport check failed") || !strings.Contains(got, "http_status=404") {
		t.Fatalf("expected log line to be written to file despite stderr failure, got: %q", got)
	}
}

func TestInitAndTailLines(t *testing.T) {
	dir := t.TempDir()
	path, err := Init(dir, false)
	if err != nil {
		t.Fatalf("Init err: %v", err)
	}
	defer Close()
	if path == "" {
		t.Fatalf("expected non-empty log path")
	}

	slog.Info("hello log", "k", "v")
	lines := TailLines(10)
	if len(lines) == 0 || !strings.Contains(lines[len(lines)-1], "hello log") {
		t.Fatalf("expected log line in TailLines, got: %+v", lines)
	}
}
