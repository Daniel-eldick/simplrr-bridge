package pairing

import (
	"errors"
	"testing"
)

// Codex round 2: an unpair request authenticated with restaurant A's token can
// queue behind a re-pair to B. When it runs, it must not delete B's binding.
func TestRevokeToken_StaleTokenCannotRemoveANewBinding(t *testing.T) {
	m, _, _ := newManager(t)
	code, _ := m.Open()
	tokA, _ := m.Pair(code, rid)
	code, _ = m.Open()
	tokB, _ := m.Pair(code, "restaurant-b")

	if err := m.RevokeToken(tokA); !errors.Is(err, ErrNotBound) {
		t.Fatalf("stale token revoke: err = %v, want ErrNotBound", err)
	}
	if got, ok := m.Verify(tokB); !ok || got != "restaurant-b" {
		t.Fatal("a stale token's unpair removed the new restaurant's binding")
	}
}

func TestRevokeToken_CurrentTokenRevokes(t *testing.T) {
	m, _, _ := newManager(t)
	code, _ := m.Open()
	tok, _ := m.Pair(code, rid)
	if err := m.RevokeToken(tok); err != nil {
		t.Fatal(err)
	}
	if m.Paired() {
		t.Fatal("current token did not unpair")
	}
}
