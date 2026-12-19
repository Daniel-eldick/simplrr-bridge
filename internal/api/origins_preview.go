//go:build preview && !dev

package api

// AllowedOrigins in a `-tags preview` build adds exactly the develop preview (practice database)
// to the production origin, so a tester can pair the real Bridge before a release. Never shipped
// to restaurants: the release build is the untagged one.
func AllowedOrigins() []string { return []string{"https://simplrr.app", developPreview} }

// PreviewBuild makes the tray label this binary "TEST BUILD — not for restaurants" on every PC.
const PreviewBuild = true
