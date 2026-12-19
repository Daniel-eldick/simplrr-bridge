package pairing

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A code shown again must still have real time left: under MinReuse left,
// a click issues a fresh code instead of one about to expire.
func TestOpen_NearlyExpiredCodeIsNotReused(t *testing.T) {
	m, c, _ := newManager(t)
	m.Open()
	c.advance(CodeTTL - 30*time.Second)
	second, _ := m.Open()  // must be a fresh window with its full 5 minutes
	c.advance(time.Minute) // past the old window's expiry
	if _, err := m.Pair(second, rid); err != nil {
		t.Fatalf("the newly shown code did not have its full time: %v", err)
	}
}

// If the corrupt file cannot even be set aside, the Bridge still starts unpaired.
func TestNew_CorruptFileThatCannotBeMovedStillStarts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pairing.json")
	os.WriteFile(path, []byte{0, 0, 0}, 0o600)
	os.MkdirAll(filepath.Join(path+".corrupt", "x"), 0o700) // rename target blocked
	m, err := New(path, time.Now)
	if err != nil {
		t.Fatalf("a corrupt file that could not be moved stopped the Bridge: %v", err)
	}
	if m.Paired() || !m.RecoveredFromCorruptFile() {
		t.Fatal("expected an unpaired, recovered start")
	}
}
