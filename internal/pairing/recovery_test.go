package pairing

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A power cut can leave pairing.json full of zeros. The Bridge must still
// start (unpaired, the bad file set aside), never refuse to run.
func TestNew_CorruptFileStartsUnpairedAndKeepsTheEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pairing.json")
	if err := os.WriteFile(path, make([]byte, 120), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := New(path, time.Now)
	if err != nil {
		t.Fatalf("a corrupt pairing file stopped the Bridge: %v", err)
	}
	if m.Paired() {
		t.Fatal("a corrupt file produced a binding")
	}
	if _, err := os.Stat(path + ".corrupt"); err != nil {
		t.Fatalf("corrupt file not set aside: %v", err)
	}
	if !m.RecoveredFromCorruptFile() {
		t.Fatal("recovery not reported, so nobody would know to pair again")
	}
}

// Memory and disk must never disagree on a security control: if the file
// cannot be removed, the token keeps working everywhere and Revoke says so.
func TestRevoke_FailedRemoveNeverResurrectsTheToken(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pairing.json")
	c := &clock{t: time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)}
	m, _ := New(path, c.now)
	code, _ := m.Open()
	tok, _ := m.Pair(code, rid)

	if err := os.Chmod(dir, 0o500); err != nil { // removal now fails
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	if err := m.Revoke(); err == nil {
		t.Skip("this filesystem allowed removal from a read-only dir")
	}
	if _, ok := m.Verify(tok); !ok {
		t.Fatal("a failed revoke killed the token in memory only; it would come back on restart")
	}
	m2, _ := New(path, c.now) // restart
	if _, ok := m2.Verify(tok); !ok {
		t.Fatal("binding on disk and in memory disagree")
	}
}

// Clicking "Pair new device" again while a code is live shows the same code,
// so a code already on screen never silently stops working.
func TestOpen_WhileACodeIsLiveReturnsTheSameCode(t *testing.T) {
	m, c, _ := newManager(t)
	first, _ := m.Open()
	c.advance(time.Minute)
	second, _ := m.Open()
	if second != first {
		t.Fatalf("second click changed the code %s → %s", first, second)
	}
	if _, err := m.Pair(first, rid); err != nil {
		t.Fatalf("the first code shown no longer works: %v", err)
	}
}

func TestOpen_AfterExpiryIssuesAFreshWindow(t *testing.T) {
	m, c, _ := newManager(t)
	first, _ := m.Open()
	c.advance(CodeTTL + time.Second)
	second, err := m.Open()
	if err != nil {
		t.Fatal(err)
	}
	if second == first {
		t.Skip("the fresh code equals the old one (1 in 10⁶)")
	}
	if _, err := m.Pair(first, rid); !errors.Is(err, ErrBadCode) {
		t.Fatalf("the expired code: err = %v, want ErrBadCode", err)
	}
}
