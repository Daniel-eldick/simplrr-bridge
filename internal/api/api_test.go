package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Daniel-eldick/simplrr-bridge/internal/print"
	"github.com/Daniel-eldick/simplrr-bridge/internal/spool"
)

// 2-c: an allowed preflight gets the exact origin and exactly our headers.
func TestAllowedPreflight_IsExact(t *testing.T) {
	e := newEnv(t)
	r := req("OPTIONS", "/v1/print", nil)
	r.Header.Set("Access-Control-Request-Method", "POST")
	w := e.do(r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != simplrr {
		t.Fatalf("ACAO = %q, want %q", got, simplrr)
	}
	if got := w.Header().Get("Access-Control-Allow-Headers"); got != "Authorization, X-Simplrr-Restaurant, Content-Type" {
		t.Fatalf("Allow-Headers = %q", got)
	}
	if w.Header().Get("Access-Control-Allow-Private-Network") != "" {
		t.Fatal("obsolete Access-Control-Allow-Private-Network header sent (verify P20)")
	}
}

// 2-c / verify I5: real responses carry the exact ACAO too, success and failure,
// or the browser rejects them and every print reads as uncertain.
func TestActualResponses_CarryTheExactOrigin(t *testing.T) {
	e := newEnv(t)
	tok := e.paired(ridA)
	ok := e.do(withToken(req("POST", "/v1/print?printer=XP-80", receipt), tok, ridA))
	bad := e.do(withToken(req("POST", "/v1/print?printer=XP-80&copies=9", receipt), tok, ridA))
	if ok.Code != http.StatusOK || bad.Code != http.StatusBadRequest {
		t.Fatalf("statuses = %d, %d, want 200, 400", ok.Code, bad.Code)
	}
	for _, w := range []*struct {
		code int
		acao string
	}{
		{ok.Code, ok.Header().Get("Access-Control-Allow-Origin")},
		{bad.Code, bad.Header().Get("Access-Control-Allow-Origin")},
	} {
		if w.acao != simplrr {
			t.Fatalf("%d response ACAO = %q, want %q", w.code, w.acao, simplrr)
		}
	}
}

// Happy path: pair over HTTP, then the token lists printers and prints.
func TestPairThenPrint(t *testing.T) {
	e := newEnv(t)
	code, _ := e.pair.Open() // the tray click
	w := e.do(req("POST", "/v1/pair", []byte(`{"code":"`+code+`","restaurantId":"`+ridA+`"}`)))
	if w.Code != http.StatusOK {
		t.Fatalf("pair status = %d (%s)", w.Code, w.Body)
	}
	tok, _ := decode(t, w)["token"].(string)
	if tok == "" {
		t.Fatal("pair returned no token")
	}

	w = e.do(withToken(req("GET", "/v1/printers", nil), tok, ""))
	var printers []spool.Printer
	if err := json.Unmarshal(w.Body.Bytes(), &printers); err != nil || w.Code != 200 || len(printers) != 1 || printers[0].Name != printer {
		t.Fatalf("printers = %d %s", w.Code, w.Body)
	}

	w = e.do(withToken(req("POST", "/v1/print?printer=XP-80&copies=2", receipt), tok, ridA))
	if w.Code != http.StatusOK || decode(t, w)["delivery"] != string(print.Submitted) {
		t.Fatalf("print = %d %s", w.Code, w.Body)
	}
	if n := len(e.fake.Docs()); n != 2 {
		t.Fatalf("spooler got %d documents, want 2", n)
	}
}

func TestStatus_ReportsTheBindingToTheTokenHolder(t *testing.T) {
	e := newEnv(t)
	tok := e.paired(ridA)
	w := e.do(withToken(req("GET", "/v1/status", nil), tok, ""))
	body := decode(t, w)
	if w.Code != 200 || body["restaurantId"] != ridA || body["version"] != testVers || body["printer"] != printer {
		t.Fatalf("status = %d %v", w.Code, body)
	}
}

func TestUnpair_RevokesTheToken(t *testing.T) {
	e := newEnv(t)
	tok := e.paired(ridA)
	if w := e.do(withToken(req("DELETE", "/v1/pair", nil), tok, "")); w.Code != http.StatusNoContent {
		t.Fatalf("unpair status = %d", w.Code)
	}
	if w := e.do(withToken(req("GET", "/v1/status", nil), tok, "")); w.Code != http.StatusUnauthorized {
		t.Fatalf("status after unpair = %d, want 401", w.Code)
	}
}

// Rows 1-e, 1-f: validation refuses before the spooler is touched.
func TestPrint_ValidationRefusesBeforeTheSpooler(t *testing.T) {
	cases := []struct {
		name   string
		target string
		body   []byte
		want   int
	}{
		{"copies=0", "/v1/print?printer=XP-80&copies=0", receipt, 400},
		{"copies=6", "/v1/print?printer=XP-80&copies=6", receipt, 400},
		{"copies not a number", "/v1/print?printer=XP-80&copies=two", receipt, 400},
		{"no printer", "/v1/print", receipt, 400},
		{"empty body", "/v1/print?printer=XP-80", nil, 400},
		{"1,048,577 B body", "/v1/print?printer=XP-80", make([]byte, print.MaxBody+1), 413},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			w := e.do(withToken(req("POST", tc.target, tc.body), e.paired(ridA), ridA))
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d", w.Code, tc.want)
			}
			if e.fake.Calls() != 0 {
				t.Fatal("an invalid job reached the spooler")
			}
			if decode(t, w)["delivery"] != string(print.NotSubmitted) {
				t.Fatal("refusal not reported as not_submitted")
			}
		})
	}
}

func TestPrint_ReportsSpoolerCertainty(t *testing.T) {
	cases := []struct {
		name   string
		target string
		failAt string
		want   int
		dlv    print.Delivery
	}{
		{"unknown printer", "/v1/print?printer=Nope", "", 404, print.NotSubmitted},
		{"open fails", "/v1/print?printer=XP-80", spool.StageOpen, 502, print.NotSubmitted},
		{"end doc fails", "/v1/print?printer=XP-80", spool.StageEndDoc, 502, print.Uncertain},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.fake.FailAt = tc.failAt
			w := e.do(withToken(req("POST", tc.target, receipt), e.paired(ridA), ridA))
			if w.Code != tc.want || decode(t, w)["delivery"] != string(tc.dlv) {
				t.Fatalf("got %d %s, want %d %s", w.Code, w.Body, tc.want, tc.dlv)
			}
		})
	}
}

// The job log records the job but never the receipt bytes.
func TestPrint_JobLogNeverHoldsTheReceipt(t *testing.T) {
	e := newEnv(t)
	e.do(withToken(req("POST", "/v1/print?printer=XP-80", receipt), e.paired(ridA), ridA))
	entries, err := e.log.Entries()
	if err != nil || len(entries) != 1 || entries[0].Delivery != "submitted" || entries[0].Bytes != len(receipt) {
		t.Fatalf("job log = %+v, %v", entries, err)
	}
	raw, _ := os.ReadFile(filepath.Join(e.dir, "jobs.log"))
	if strings.Contains(string(raw), "RECEIPT-MARKER") || strings.Contains(string(raw), "123456") {
		t.Fatalf("job log contains receipt bytes: %s", raw)
	}
}

func TestUnknownRoute(t *testing.T) {
	e := newEnv(t)
	if w := e.do(req("GET", "/v2/anything", nil)); w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}
