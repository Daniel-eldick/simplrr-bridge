//go:build !dev && !preview

package api

// AllowedOrigins is the exact Origin allowlist. A release build accepts only
// Simplrr's production origin.
func AllowedOrigins() []string { return []string{"https://simplrr.app"} }

// PreviewBuild is false: the release build is the one restaurants run.
const PreviewBuild = false
