package api

import (
	"net/http"
	"testing"

	"github.com/Daniel-eldick/simplrr-bridge/internal/spool"
)

// A stopped print spooler is reported, never shown as "no default printer".
func TestStatus_ReportsASpoolerFailure(t *testing.T) {
	e := newEnv(t)
	tok := e.paired(ridA)
	e.fake.FailAt = spool.StageList
	w := e.do(withToken(req("GET", "/v1/status", nil), tok, ""))
	if w.Code != http.StatusBadGateway {
		t.Fatalf("status with a failing spooler = %d %s, want 502", w.Code, w.Body)
	}
}
