package api

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Daniel-eldick/simplrr-bridge/internal/pairing"
)

func pairBody(code string) []byte {
	return []byte(`{"code":"` + code + `","restaurantId":"` + ridA + `"}`)
}

func otherCode(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

// 2.0n (h) at the HTTP seam: after 5 wrong codes even the right one gets 401.
func TestPairHTTP_FiveWrongCodesCloseTheWindow(t *testing.T) {
	e := newEnv(t)
	code, _ := e.pair.Open()
	for i := 1; i <= pairing.MaxAttempts; i++ {
		if w := e.do(req("POST", "/v1/pair", pairBody(otherCode(code)))); w.Code != http.StatusUnauthorized {
			t.Fatalf("wrong code %d: status %d, want 401", i, w.Code)
		}
	}
	if w := e.do(req("POST", "/v1/pair", pairBody(code))); w.Code != http.StatusUnauthorized {
		t.Fatalf("right code after the window closed: status %d, want 401", w.Code)
	}
	if e.pair.Paired() || e.fake.Calls() != 0 {
		t.Fatal("a closed window still bound the Bridge or touched the spooler")
	}
}

// 2.0n (i) at the HTTP seam: a code older than 5 minutes gets 401.
func TestPairHTTP_ExpiredCodeIsRefused(t *testing.T) {
	e := newEnv(t)
	code, _ := e.pair.Open()
	e.now = e.now.Add(pairing.CodeTTL + time.Second)
	if w := e.do(req("POST", "/v1/pair", pairBody(code))); w.Code != http.StatusUnauthorized {
		t.Fatalf("expired code: status %d, want 401", w.Code)
	}
	if e.pair.Paired() {
		t.Fatal("an expired code bound the Bridge")
	}
}

// The pair response carries the token: nothing may cache it.
func TestPairHTTP_TokenResponseIsNotCacheable(t *testing.T) {
	e := newEnv(t)
	code, _ := e.pair.Open()
	w := e.do(req("POST", "/v1/pair", pairBody(code)))
	if w.Code != http.StatusOK {
		t.Fatalf("pair status %d", w.Code)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
}

// Server-side failures never leak file paths (they hold the Windows user name).
func TestInternalErrors_DoNotLeakPaths(t *testing.T) {
	e := newEnv(t)
	tok := e.paired(ridA)
	if err := chmodDir(e.dir, 0o500); err != nil { // Revoke can no longer delete
		t.Fatal(err)
	}
	t.Cleanup(func() { chmodDir(e.dir, 0o700) })
	w := e.do(withToken(req("DELETE", "/v1/pair", nil), tok, ""))
	if w.Code != http.StatusInternalServerError {
		t.Skipf("revoke did not fail on this filesystem (status %d)", w.Code)
	}
	if strings.Contains(w.Body.String(), e.dir) || strings.Contains(w.Body.String(), "pairing.json") {
		t.Fatalf("error body leaks a path: %s", w.Body)
	}
}
