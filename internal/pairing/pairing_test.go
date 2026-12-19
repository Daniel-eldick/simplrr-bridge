package pairing

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const rid = "8c9405cd-0000-4000-8000-000000000001"

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newManager(t *testing.T) (*Manager, *clock, string) {
	t.Helper()
	c := &clock{t: time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)}
	path := filepath.Join(t.TempDir(), "pairing.json")
	m, err := New(path, c.now)
	if err != nil {
		t.Fatal(err)
	}
	return m, c, path
}

func wrong(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

func TestOpen_IssuesASixDigitCode(t *testing.T) {
	m, _, _ := newManager(t)
	code, err := m.Open()
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^\d{6}$`).MatchString(code) {
		t.Fatalf("code %q is not 6 digits", code)
	}
}

// Happy pair: the right code inside the window yields a token that verifies.
func TestPair_RightCodeYieldsAWorkingToken(t *testing.T) {
	m, _, _ := newManager(t)
	code, _ := m.Open()
	token, err := m.Pair(code, rid)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 {
		t.Fatalf("token is not 32 random bytes in base64url (len %d, err %v)", len(raw), err)
	}
	got, ok := m.Verify(token)
	if !ok || got != rid {
		t.Fatalf("Verify = (%q, %v), want (%q, true)", got, ok, rid)
	}
	if _, err := m.Pair(code, rid); !errors.Is(err, ErrNoWindow) {
		t.Fatalf("the same code worked twice: %v", err)
	}
}

// 2.0n (k): no pairing window open → refused.
func TestPair_WithNoWindowIsRefused(t *testing.T) {
	m, _, _ := newManager(t)
	if _, err := m.Pair("123456", rid); !errors.Is(err, ErrNoWindow) {
		t.Fatalf("err = %v, want ErrNoWindow", err)
	}
	if m.Paired() {
		t.Fatal("refused pair still bound the Bridge")
	}
}

// 2.0n (h): after 5 wrong codes the window closes, so even the right code fails.
func TestPair_FiveWrongCodesCloseTheWindow(t *testing.T) {
	m, _, _ := newManager(t)
	code, _ := m.Open()
	for i := 1; i <= MaxAttempts; i++ {
		if _, err := m.Pair(wrong(code), rid); !errors.Is(err, ErrBadCode) {
			t.Fatalf("attempt %d: err = %v, want ErrBadCode", i, err)
		}
	}
	if _, err := m.Pair(code, rid); !errors.Is(err, ErrNoWindow) {
		t.Fatalf("right code after 5 wrong ones: err = %v, want ErrNoWindow", err)
	}
	if m.Paired() {
		t.Fatal("the Bridge was bound after the window closed")
	}
}

// 2.0n (i): the code expires after 5 minutes (300 s + 1 s → refused).
func TestPair_ExpiredCodeIsRefused(t *testing.T) {
	m, c, _ := newManager(t)
	code, _ := m.Open()
	c.advance(CodeTTL + time.Second)
	if _, err := m.Pair(code, rid); !errors.Is(err, ErrExpired) {
		t.Fatalf("err = %v, want ErrExpired", err)
	}
	if _, err := m.Pair(code, rid); !errors.Is(err, ErrNoWindow) {
		t.Fatalf("an expired window stayed open: %v", err)
	}
}

func TestPair_JustInsideTheWindowWorks(t *testing.T) {
	m, c, _ := newManager(t)
	code, _ := m.Open()
	c.advance(CodeTTL)
	if _, err := m.Pair(code, rid); err != nil {
		t.Fatalf("pairing at exactly 5 minutes failed: %v", err)
	}
}

func TestPair_RequiresARestaurantID(t *testing.T) {
	m, _, _ := newManager(t)
	code, _ := m.Open()
	if _, err := m.Pair(code, "  "); !errors.Is(err, ErrNoRestaurant) {
		t.Fatalf("err = %v, want ErrNoRestaurant", err)
	}
}

// 2.0n (d): an invalid token never verifies.
func TestVerify_RejectsUnknownTokens(t *testing.T) {
	m, _, _ := newManager(t)
	code, _ := m.Open()
	token, _ := m.Pair(code, rid)
	for _, bad := range []string{"", "nope", token + "x", strings.ToUpper(token)} {
		if bad == token {
			continue
		}
		if _, ok := m.Verify(bad); ok {
			t.Fatalf("Verify(%q) succeeded", bad)
		}
	}
}

// 2.0n (f): revoking invalidates the token at once and removes the file.
func TestRevoke_InvalidatesTheToken(t *testing.T) {
	m, _, path := newManager(t)
	code, _ := m.Open()
	token, _ := m.Pair(code, rid)
	if err := m.Revoke(); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Verify(token); ok {
		t.Fatal("a revoked token still verifies")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pairing file still on disk after revoke: %v", err)
	}
}

// The binding survives a restart, and the file holds only the token's hash.
func TestBinding_SurvivesRestartAndStoresOnlyTheHash(t *testing.T) {
	m, c, path := newManager(t)
	code, _ := m.Open()
	token, _ := m.Pair(code, rid)

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), token) {
		t.Fatal("pairing.json contains the raw token")
	}
	m2, err := New(path, c.now)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := m2.Verify(token); !ok || got != rid {
		t.Fatalf("after restart Verify = (%q, %v)", got, ok)
	}
}
