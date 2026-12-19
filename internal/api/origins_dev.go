//go:build dev

package api

// AllowedOrigins in a `-tags dev` build adds the local Vite server. Release builds never include
// it. (The Phase 0 spike site was removed from every build: plan follow-up 6.)
func AllowedOrigins() []string {
	return []string{"https://simplrr.app", "http://localhost:5173"}
}

// PreviewBuild is false in a dev build (it runs only on a developer's machine).
const PreviewBuild = false
