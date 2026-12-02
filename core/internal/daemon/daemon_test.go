package daemon

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTailLogString(t *testing.T) {
	if got := TailLogString("", 10); got != "" {
		t.Fatalf("expected empty output, got %q", got)
	}
	got := TailLogString("l1\nl2\nl3\nl4\n", 2)
	if got != "l3\nl4" {
		t.Fatalf("expected %q, got %q", "l3\nl4", got)
	}
}

func TestRotatingLogWriterRotatesHourlyAndBySize(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "daemon.log")
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	w, err := newRotatingLogWriterWithClock(logPath, time.Hour, 32, func() time.Time { return now })
	if err != nil {
		t.Fatalf("newRotatingLogWriterWithClock: %v", err)
	}
	defer w.Close()

	if _, err := w.Write([]byte("hour-1\n")); err != nil {
		t.Fatalf("write hour-1: %v", err)
	}

	now = now.Add(time.Hour)
	if _, err := w.Write([]byte("hour-2\n")); err != nil {
		t.Fatalf("write hour-2: %v", err)
	}

	oldData, err := os.ReadFile(logPath + ".old")
	if err != nil || string(oldData) != "hour-1\n" {
		t.Fatalf("expected hour-1 in .old, got %q (%v)", string(oldData), err)
	}
	curData, err := os.ReadFile(logPath)
	if err != nil || string(curData) != "hour-2\n" {
		t.Fatalf("expected hour-2 in current log, got %q (%v)", string(curData), err)
	}

	// Size-based rotation within the same hour.
	if _, err := w.Write([]byte("012345678901234567890123456789\n")); err != nil {
		t.Fatalf("write oversize: %v", err)
	}
	oldData2, err := os.ReadFile(logPath + ".old")
	if err != nil || string(oldData2) != "hour-2\n" {
		t.Fatalf("expected hour-2 rotated to .old on size limit, got %q (%v)", string(oldData2), err)
	}
}
