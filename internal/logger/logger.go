package logger

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	logFileName   = "endfield-checkin.log"
	maxLogBytes   = 2 * 1024 * 1024 // 2 MiB
	backupSuffix  = ".1"
)

var (
	mu      sync.Mutex
	logFile *os.File
	logPath string
)

// Init configures the global slog logger to write both to stderr and a rotating
// file inside logDir.
func Init(logDir string, debug bool) (string, error) {
	mu.Lock()
	defer mu.Unlock()

	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return "", err
	}

	path := filepath.Join(logDir, logFileName)
	rotateIfNeeded(path)

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return "", err
	}

	if logFile != nil {
		_ = logFile.Close()
	}
	logFile = f
	logPath = path

	level := slog.LevelInfo
	if debug {
		level = slog.LevelDebug
	}

	w := io.MultiWriter(os.Stderr, f)
	handler := slog.NewTextHandler(w, &slog.HandlerOptions{
		Level: level,
	})
	slog.SetDefault(slog.New(handler))
	return path, nil
}

// Close flushes and closes the active log file.
func Close() {
	mu.Lock()
	defer mu.Unlock()
	if logFile != nil {
		_ = logFile.Sync()
		_ = logFile.Close()
		logFile = nil
	}
}

// Path returns the active log file path.
func Path() string {
	mu.Lock()
	defer mu.Unlock()
	return logPath
}

// TailLines returns up to the last n lines from the active log file.
func TailLines(n int) []string {
	p := Path()
	if p == "" || n <= 0 {
		return nil
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\r\n"), "\n")
	if len(lines) <= n {
		return lines
	}
	return lines[len(lines)-n:]
}

// MaskSecret masks sensitive tokens/credentials for safe logging.
func MaskSecret(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "<empty>"
	}
	if len(value) <= 10 {
		return "***"
	}
	return value[:4] + "..." + value[len(value)-4:]
}

func rotateIfNeeded(path string) {
	info, err := os.Stat(path)
	if err != nil || info.Size() < maxLogBytes {
		return
	}
	backup := path + backupSuffix
	_ = os.Remove(backup)
	_ = os.Rename(path, backup)
}
