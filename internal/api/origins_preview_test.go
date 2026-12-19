//go:build preview && !dev

package api

import (
	"net/http"
	"testing"
)

// A `-tags preview` build is the pre-release test Bridge (SIMPLRR_BRIDGE_MVP 4.0): it adds
// EXACTLY the develop branch preview, which talks to the practice database, and nothing else.
func TestPreviewBuild_AddsExactlyTheDevelopPreviewOrigin(t *testing.T) {
	if !PreviewBuild {
		t.Fatal("a -tags preview build must report PreviewBuild = true (the tray labels it TEST BUILD)")
	}
	want := []string{simplrr, developPreview}
	got := AllowedOrigins()
	if len(got) != len(want) {
		t.Fatalf("preview origins = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("preview origins = %v, want %v", got, want)
		}
	}
}

// The preview build still refuses the local Vite server and the retired spike site.
func TestPreviewBuild_RejectsDevAndSpikeOrigins(t *testing.T) {
	for _, origin := range []string{"http://localhost:5173", "https://simplrr-bridge-test.vercel.app"} {
		e := newEnv(t)
		r := withToken(req("POST", "/v1/print?printer=XP-80", receipt), e.paired(ridA), ridA)
		r.Header.Set("Origin", origin)
		if w := e.do(r); w.Code != http.StatusForbidden || e.fake.Calls() != 0 {
			t.Fatalf("preview build let %s through (status %d, spooler calls %d)", origin, w.Code, e.fake.Calls())
		}
	}
}
