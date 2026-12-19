package joblog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// While rotation keeps failing, print jobs are still recorded (the file
// overshoots a little), up to a hard cap of 2 × MaxBytes.
func TestLog_EntriesAreKeptWhileRotationKeepsFailing(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := os.MkdirAll(filepath.Join(dir, rotatedName, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	e := entry("big")
	e.Printer = strings.Repeat("p", 1000)
	written := int64(0)
	for written < 2*MaxBytes+50_000 {
		n, err := l.append(e)
		if err != nil {
			if written <= MaxBytes {
				t.Fatalf("an entry was dropped at %d B, before the log was even full: %v", written, err)
			}
			if written < 2*MaxBytes-4096 { // one ~1.1 KB line short of the cap is fine
				t.Fatalf("an entry was dropped at %d B, well under the %d B cap: %v", written, 2*MaxBytes, err)
			}
			break // the hard cap stopped it
		}
		written += int64(n)
	}
	fi, _ := os.Stat(filepath.Join(dir, fileName))
	if fi.Size() <= MaxBytes {
		t.Fatalf("jobs.log is %d B: entries past %d B were not kept", fi.Size(), MaxBytes)
	}
	if fi.Size() > 2*MaxBytes {
		t.Fatalf("jobs.log is %d B, over the %d B hard cap", fi.Size(), 2*MaxBytes)
	}
}

// Rename AND reopen fail together; once the causes clear, logging recovers.
func TestLog_RecoversWhenRenameAndReopenBothFailed(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	blocker := filepath.Join(dir, rotatedName)
	os.MkdirAll(filepath.Join(blocker, "x"), 0o700)
	cur := filepath.Join(dir, fileName)

	e := entry("big")
	e.Printer = strings.Repeat("p", 1000)
	for written := int64(0); written < MaxBytes-2_000; {
		n, _ := l.append(e)
		written += int64(n)
	}
	os.Chmod(cur, 0o000) // the reopen will now fail too
	failures := 0
	for i := 0; i < 5; i++ {
		if _, err := l.append(e); err != nil { // crosses MaxBytes: rename fails, reopen fails
			failures++
		}
	}
	if failures == 0 {
		t.Skip("chmod 000 did not block the reopen (running as root?)")
	}
	os.Chmod(cur, 0o600)
	os.RemoveAll(blocker)
	if err := l.Append(entry("after")); err != nil {
		t.Fatalf("logging stayed dead after both causes cleared: %v", err)
	}
}
