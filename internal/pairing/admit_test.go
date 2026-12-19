package pairing

import (
	"testing"
	"time"
)

// A print admitted under the binding finishes before Revoke takes effect, and
// nothing is admitted once Revoke has returned.
func TestAdmit_RevokeWaitsForAnAdmittedPrintThenAdmitsNothing(t *testing.T) {
	m, _, _ := newManager(t)
	code, _ := m.Open()
	tok, _ := m.Pair(code, rid)

	release, ok := m.Admit(tok, rid)
	if !ok {
		t.Fatal("a valid token was not admitted")
	}
	revoked := make(chan struct{})
	go func() { m.Revoke(); close(revoked) }()
	select {
	case <-revoked:
		t.Fatal("Revoke returned while an admitted print was still spooling")
	case <-time.After(50 * time.Millisecond):
	}
	release()
	select {
	case <-revoked:
	case <-time.After(5 * time.Second):
		t.Fatal("Revoke never completed after the print released")
	}
	if _, ok := m.Admit(tok, rid); ok {
		t.Fatal("a revoked token was admitted")
	}
}

func TestAdmit_RefusesAnotherRestaurant(t *testing.T) {
	m, _, _ := newManager(t)
	code, _ := m.Open()
	tok, _ := m.Pair(code, rid)
	if _, ok := m.Admit(tok, "some-other-restaurant"); ok {
		t.Fatal("a token was admitted for a restaurant it is not bound to")
	}
}
