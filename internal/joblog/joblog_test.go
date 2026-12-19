package joblog

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func entry(id string) Entry {
	return Entry{JobID: id, At: time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC), Printer: "XP-80", Bytes: 120, Copies: 1, Delivery: "submitted"}
}

func TestLog_SurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Append(entry("job-1")); err != nil {
		t.Fatal(err)
	}
	l.Close()

	l2, err := Open(dir) // the Bridge restarted
	if err != nil {
		t.Fatal(err)
	}
	defer l2.Close()
	if err := l2.Append(entry("job-2")); err != nil {
		t.Fatal(err)
	}
	got, err := l2.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].JobID != "job-1" || got[1].JobID != "job-2" {
		t.Fatalf("after restart the log holds %+v, want job-1 then job-2", got)
	}
	if !reflect.DeepEqual(got[0], entry("job-1")) {
		t.Fatalf("entry did not round-trip: %+v", got[0])
	}
}

// The log never carries receipt bytes (they hold customer names and phones):
// an Entry has no field that could hold them.
func TestEntry_HasNoPayloadField(t *testing.T) {
	want := []string{"JobID", "At", "Printer", "Bytes", "Copies", "Delivery", "Error"}
	typ := reflect.TypeOf(Entry{})
	var got []string
	for i := 0; i < typ.NumField(); i++ {
		got = append(got, typ.Field(i).Name)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Entry fields = %v, want exactly %v (a new field could carry receipt bytes)", got, want)
	}
}

// Rotation at 5 MiB keeps exactly 2 files, however much is written.
func TestLog_RotatesAt5MiBAndKeepsTwoFiles(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	e := entry("x")
	e.Printer = strings.Repeat("p", 1000) // ~1.1 KB per line, to keep the loop short
	written := int64(0)
	for written < MaxBytes+1 { // 5,242,881 B
		n, err := l.append(e)
		if err != nil {
			t.Fatal(err)
		}
		written += int64(n)
	}
	assertFiles(t, dir, []string{"jobs.log", "jobs.log.1"})
	if fi, _ := os.Stat(filepath.Join(dir, "jobs.log")); fi.Size() > MaxBytes {
		t.Fatalf("current log is %d B, over the %d B cap", fi.Size(), MaxBytes)
	}

	for written < 3*MaxBytes { // keep writing: still only 2 files
		n, err := l.append(e)
		if err != nil {
			t.Fatal(err)
		}
		written += int64(n)
	}
	assertFiles(t, dir, []string{"jobs.log", "jobs.log.1"})
}

func assertFiles(t *testing.T, dir string, want []string) {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range ents {
		got = append(got, e.Name())
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("log dir holds %v, want %v", got, want)
	}
}
