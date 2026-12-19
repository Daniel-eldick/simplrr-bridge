//go:build !dev && !preview

package api

import (
	"net/http"
	"testing"
)

// 2.0n (g): the release build accepts only https://simplrr.app.
func TestReleaseBuild_RejectsDevOrigins(t *testing.T) {
	if PreviewBuild {
		t.Fatal("the release build must report PreviewBuild = false")
	}
	if got := AllowedOrigins(); len(got) != 1 || got[0] != simplrr {
		t.Fatalf("release origins = %v, want only %s", got, simplrr)
	}
	for _, origin := range []string{"http://localhost:5173", "https://simplrr-bridge-test.vercel.app", developPreview} {
		e := newEnv(t)
		r := withToken(req("POST", "/v1/print?printer=XP-80", receipt), e.paired(ridA), ridA)
		r.Header.Set("Origin", origin)
		if w := e.do(r); w.Code != http.StatusForbidden || e.fake.Calls() != 0 {
			t.Fatalf("release build let %s through (status %d, spooler calls %d)", origin, w.Code, e.fake.Calls())
		}
	}
}
