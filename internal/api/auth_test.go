package api

import (
	"net/http"
	"strings"
	"testing"
)

var receipt = []byte("RECEIPT-MARKER-Jane-Doe-+961-3-123456\n")

// 2.0n: every refused request leaves the spooler untouched.
func TestNegativePaths_NeverReachTheSpooler(t *testing.T) {
	cases := []struct {
		name  string
		build func(e *env) *http.Request
		want  int
	}{
		{"(a) foreign Origin", func(e *env) *http.Request {
			r := withToken(req("POST", "/v1/print?printer=XP-80", receipt), e.paired(ridA), ridA)
			r.Header.Set("Origin", "https://evil.example")
			return r
		}, http.StatusForbidden},
		{"(a) Origin that only shares a prefix", func(e *env) *http.Request {
			r := withToken(req("POST", "/v1/print?printer=XP-80", receipt), e.paired(ridA), ridA)
			r.Header.Set("Origin", "https://simplrr.app.evil.example")
			return r
		}, http.StatusForbidden},
		{"(b) no Origin", func(e *env) *http.Request {
			r := withToken(req("POST", "/v1/print?printer=XP-80", receipt), e.paired(ridA), ridA)
			r.Header.Del("Origin")
			return r
		}, http.StatusForbidden},
		{"(c) Host is not loopback:17777 (DNS rebinding)", func(e *env) *http.Request {
			r := withToken(req("POST", "/v1/print?printer=XP-80", receipt), e.paired(ridA), ridA)
			r.Host = "evil.example:17777"
			return r
		}, http.StatusForbidden},
		{"(c) Host without the port", func(e *env) *http.Request {
			r := withToken(req("GET", "/v1/printers", nil), e.paired(ridA), "")
			r.Host = "localhost"
			return r
		}, http.StatusForbidden},
		{"(d) missing token", func(e *env) *http.Request {
			e.paired(ridA)
			r := req("POST", "/v1/print?printer=XP-80", receipt)
			r.Header.Set("X-Simplrr-Restaurant", ridA)
			return r
		}, http.StatusUnauthorized},
		{"(d) invalid token", func(e *env) *http.Request {
			e.paired(ridA)
			return withToken(req("POST", "/v1/print?printer=XP-80", receipt), "not-the-token", ridA)
		}, http.StatusUnauthorized},
		{"(d) invalid token on printers", func(e *env) *http.Request {
			e.paired(ridA)
			return withToken(req("GET", "/v1/printers", nil), "not-the-token", "")
		}, http.StatusUnauthorized},
		{"(e) token bound to A, header says B", func(e *env) *http.Request {
			return withToken(req("POST", "/v1/print?printer=XP-80", receipt), e.paired(ridA), ridB)
		}, http.StatusForbidden},
		{"(e) restaurant header missing on print", func(e *env) *http.Request {
			return withToken(req("POST", "/v1/print?printer=XP-80", receipt), e.paired(ridA), "")
		}, http.StatusForbidden},
		{"(f) revoked token", func(e *env) *http.Request {
			tok := e.paired(ridA)
			if err := e.pair.Revoke(); err != nil {
				e.t.Fatal(err)
			}
			return withToken(req("POST", "/v1/print?printer=XP-80", receipt), tok, ridA)
		}, http.StatusUnauthorized},
		{"(k) pair with no pairing window open", func(e *env) *http.Request {
			return req("POST", "/v1/pair", []byte(`{"code":"123456","restaurantId":"`+ridA+`"}`))
		}, http.StatusUnauthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			w := e.do(tc.build(e))
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", w.Code, tc.want, w.Body)
			}
			if n := e.fake.Calls(); n != 0 {
				t.Fatalf("the spooler was called %d times on a refused request", n)
			}
			if body := decode(t, w); body["delivery"] != "not_submitted" {
				t.Fatalf("refusal body delivery = %v, want not_submitted", body["delivery"])
			}
		})
	}
}

// 2.0n (l): a foreign-origin preflight gets no CORS headers at all.
func TestForeignPreflight_GetsNoCORSHeaders(t *testing.T) {
	e := newEnv(t)
	r := req("OPTIONS", "/v1/print", nil)
	r.Header.Set("Origin", "https://evil.example")
	r.Header.Set("Access-Control-Request-Method", "POST")
	w := e.do(r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
	for k := range w.Header() {
		if strings.HasPrefix(k, "Access-Control-") {
			t.Fatalf("foreign preflight got %s", k)
		}
	}
	if e.fake.Calls() != 0 {
		t.Fatal("a preflight reached the spooler")
	}
}

// 2.0n (m): health without a token never reveals which restaurant is bound.
func TestHealth_NeverRevealsTheRestaurant(t *testing.T) {
	e := newEnv(t)
	e.paired(ridA)
	w := e.do(req("GET", "/v1/health", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if strings.Contains(w.Body.String(), ridA) || strings.Contains(w.Body.String(), "restaurant") {
		t.Fatalf("health leaked the binding: %s", w.Body)
	}
	body := decode(t, w)
	if body["paired"] != true || body["version"] != testVers {
		t.Fatalf("health = %v, want {version, paired:true}", body)
	}
}
