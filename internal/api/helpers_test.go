package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Daniel-eldick/simplrr-bridge/internal/joblog"
	"github.com/Daniel-eldick/simplrr-bridge/internal/pairing"
	"github.com/Daniel-eldick/simplrr-bridge/internal/server"
	"github.com/Daniel-eldick/simplrr-bridge/internal/spool"
)

const (
	simplrr  = "https://simplrr.app"
	host     = "127.0.0.1:17777"
	ridA     = "8c9405cd-0000-4000-8000-00000000000a"
	ridB     = "4592cba7-0000-4000-8000-00000000000b"
	printer  = "XP-80"
	testVers = "0.1.0-test"
)

type env struct {
	t    *testing.T
	fake *spool.Fake
	pair *pairing.Manager
	log  *joblog.Log
	dir  string
	h    http.Handler
	now  time.Time // the pairing clock; advance it with e.now = e.now.Add(d)
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	e := &env{t: t, dir: dir, now: time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)}
	pm, err := pairing.New(filepath.Join(dir, "pairing.json"), func() time.Time { return e.now })
	if err != nil {
		t.Fatal(err)
	}
	jl, err := joblog.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { jl.Close() })
	f := &spool.Fake{Printers: []spool.Printer{{Name: printer, Default: true, Status: "ready"}}}
	h := Handler(Deps{
		Spooler: f, Pairing: pm, Log: jl,
		Origins: AllowedOrigins(), Hosts: server.AllowedHosts(server.DefaultConfig()),
		Version: testVers,
	})
	e.fake, e.pair, e.log, e.h = f, pm, jl, h
	return e
}

// req builds a request that passes Host and Origin checks unless overridden.
func req(method, target string, body []byte) *http.Request {
	r := httptest.NewRequest(method, target, bytes.NewReader(body))
	r.Host = host
	r.Header.Set("Origin", simplrr)
	return r
}

func (e *env) do(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	if got := w.Header().Get("X-Bridge-Version"); got != testVers {
		e.t.Fatalf("%s %s → %d without X-Bridge-Version (got %q)", r.Method, r.URL, w.Code, got)
	}
	return w
}

// paired pairs the Bridge to rid and returns the token, without touching the spooler.
func (e *env) paired(rid string) string {
	e.t.Helper()
	code, err := e.pair.Open()
	if err != nil {
		e.t.Fatal(err)
	}
	tok, err := e.pair.Pair(code, rid)
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

func withToken(r *http.Request, token, rid string) *http.Request {
	r.Header.Set("Authorization", "Bearer "+token)
	if rid != "" {
		r.Header.Set("X-Simplrr-Restaurant", rid)
	}
	return r
}

func decode(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	raw, _ := io.ReadAll(w.Body)
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("response %d is not a JSON object: %q", w.Code, raw)
	}
	return m
}
