//go:build dev

package api

import "testing"

// The Phase 0 spike site is gone from every build (plan follow-up 6): dev adds only local Vite.
func TestDevBuild_AddsExactlyTheLocalViteOrigin(t *testing.T) {
	want := []string{simplrr, "http://localhost:5173"}
	got := AllowedOrigins()
	if len(got) != len(want) {
		t.Fatalf("dev origins = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("dev origins = %v, want %v", got, want)
		}
	}
}
