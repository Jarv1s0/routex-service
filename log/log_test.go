package log

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRotatingLogFileRotatesAtMaxBytes(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "routex-service.log")
	previous := filepath.Join(dir, "routex-service.previous.log")

	rf, err := newRotatingLogFile(current, previous, 32)
	if err != nil {
		t.Fatalf("newRotatingLogFile failed: %v", err)
	}
	defer rf.Close()

	if _, err := rf.Write([]byte("12345678901234567890\n")); err != nil {
		t.Fatalf("first write failed: %v", err)
	}
	if _, err := rf.Write([]byte("abcdefghijklmnopqrst\n")); err != nil {
		t.Fatalf("second write failed: %v", err)
	}

	prevData, err := os.ReadFile(previous)
	if err != nil {
		t.Fatalf("expected previous log file after rotation: %v", err)
	}
	if string(prevData) != "12345678901234567890\n" {
		t.Fatalf("unexpected previous log content: %q", string(prevData))
	}

	currData, err := os.ReadFile(current)
	if err != nil {
		t.Fatalf("expected current log file after rotation: %v", err)
	}
	if string(currData) != "abcdefghijklmnopqrst\n" {
		t.Fatalf("unexpected current log content: %q", string(currData))
	}
}
