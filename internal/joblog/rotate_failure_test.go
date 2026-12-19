package joblog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// If rotation fails (jobs.log.1 held open by antivirus, say), logging carries
// on, and once the cause clears the next append rotates normally.
func TestLog_FailedRotationKeepsLoggingAndRecovers(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	// A non-empty directory named jobs.log.1 makes the rename fail.
	blocker := filepath.Join(dir, rotatedName)
	if err := os.MkdirAll(filepath.Join(blocker, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	e := entry("big")
	e.Printer = strings.Repeat("p", 1000)
	for written := int64(0); written < MaxBytes+1; {
		n, err := l.append(e)
		if err != nil {
			t.Fatalf("an entry was lost while rotation was blocked: %v", err)
		}
		written += int64(n)
	}
	if fi, _ := os.Stat(blocker); !fi.IsDir() {
		t.Fatal("rotation was not actually blocked; the test did not exercise the failure path")
	}

	os.RemoveAll(blocker) // the cause goes away
	if err := l.Append(entry("after")); err != nil {
		t.Fatalf("logging stayed dead after the cause cleared: %v", err)
	}
	fi, err := os.Stat(blocker)
	if err != nil || !fi.Mode().IsRegular() {
		t.Fatalf("rotation did not resume once unblocked (jobs.log.1: %v, %v)", fi, err)
	}
}
