package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// gatedBody signals when the handler starts reading, then blocks until released.
type gatedBody struct {
	started chan struct{}
	release chan struct{}
	data    []byte
	once    bool
}

func (g *gatedBody) Read(p []byte) (int, error) {
	if !g.once {
		g.once = true
		close(g.started)
		<-g.release
	}
	if len(g.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, g.data)
	g.data = g.data[n:]
	return n, nil
}

// Codex round 1 Blocker: authentication happens before the body is read. If
// the owner unpairs (or re-pairs to another restaurant) while the body is
// still uploading, the job must not reach the printer.
func TestPrint_RevokedDuringUploadNeverPrints(t *testing.T) {
	for _, rebind := range []bool{false, true} {
		name := "revoked"
		if rebind {
			name = "revoked and re-paired to another restaurant"
		}
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			tok := e.paired(ridA)
			body := &gatedBody{started: make(chan struct{}), release: make(chan struct{}), data: receipt}
			r := withToken(req("POST", "/v1/print?printer=XP-80", nil), tok, ridA)
			r.Body = io.NopCloser(body)

			w := httptest.NewRecorder()
			done := make(chan struct{})
			go func() { e.h.ServeHTTP(w, r); close(done) }()

			select {
			case <-body.started: // authenticated, now uploading
			case <-time.After(5 * time.Second):
				t.Fatal("handler never started reading the body")
			}
			revoked := make(chan error, 1)
			go func() { revoked <- e.pair.Revoke() }()
			select {
			case err := <-revoked:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Revoke blocked behind an upload that has not been admitted to print")
			}
			if rebind {
				e.paired(ridB)
			}
			close(body.release)
			<-done

			if n := e.fake.Calls(); n != 0 {
				t.Fatalf("a job authenticated before the revoke reached the spooler (%d calls)", n)
			}
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", w.Code)
			}
		})
	}
}
