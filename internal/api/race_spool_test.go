package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Codex round 2 coverage note: while a job is inside the spooler, an Unpair
// waits for it to finish — the binding is not changed under a running job.
// (Releasing the admission before print.Run returns would fail this test.)
func TestPrint_UnpairWaitsForAJobInsideTheSpooler(t *testing.T) {
	e := newEnv(t)
	tok := e.paired(ridA)
	e.fake.Hold, e.fake.Entered = make(chan struct{}), make(chan struct{})

	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		e.h.ServeHTTP(w, withToken(req("POST", "/v1/print?printer=XP-80", receipt), tok, ridA))
		close(done)
	}()
	select {
	case <-e.fake.Entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the job never reached the spooler")
	}

	revoked := make(chan struct{})
	go func() { e.pair.Revoke(); close(revoked) }()
	select {
	case <-revoked:
		t.Fatal("Unpair completed while a job was still inside the spooler")
	case <-time.After(50 * time.Millisecond):
	}
	close(e.fake.Hold)
	<-done
	<-revoked
	if w.Code != http.StatusOK || len(e.fake.Docs()) != 1 {
		t.Fatalf("the admitted job did not complete: %d, %d docs", w.Code, len(e.fake.Docs()))
	}
}
