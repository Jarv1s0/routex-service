package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBoundedLogWriterTracksSizeAndTrims(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "core.log")
	writer := newBoundedLogWriter(coreLogSettings{
		path:     logPath,
		saveLogs: true,
		maxBytes: 100,
	})
	defer writer.Close()

	for i := 0; i < 15; i++ {
		line := "line-entry-1234567890\n"
		if _, err := writer.Write([]byte(line)); err != nil {
			t.Fatalf("Write failed: %v", err)
		}
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if int64(len(data)) > 100 {
		t.Fatalf("expected log file <= 100 bytes, got %d", len(data))
	}
	if !strings.HasSuffix(string(data), "line-entry-1234567890\n") {
		t.Fatalf("expected tail line to be preserved, got %q", string(data))
	}
}
