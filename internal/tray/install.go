// Package tray owns everything a person sees or that touches the Windows
// session: the tray icon and menu, the single-instance lock, the install copy
// and the per-user autostart entry. Only install.go is OS-independent, so the
// install rules are unit-tested; the rest is checked by hand (plan task 4.2).
package tray

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ExeName is the installed executable's file name.
const ExeName = "SimplrrBridge.exe"

// RunValue is the HKCU Run entry for path: quoted, so spaces in the
// Windows profile path don't break autostart.
func RunValue(path string) string { return `"` + path + `"` }

// ProtocolCommand is the command behind the simplrr-bridge: link: the quoted
// installed path and NOTHING else. There is deliberately no %1: the link text
// (simplrr-bridge:open) never reaches the Bridge, which ignores its arguments.
func ProtocolCommand(path string) string { return `"` + path + `"` }

// previewLabel prefixes the tray status line of a `-tags preview` build: once installed, a test
// Bridge has the same file name, Run key and data folder as a release one, so this first line of the
// tray menu (and the hover tooltip) is what tells a person which build is running (plan 4.2 (0)/(1)).
const previewLabel = "TEST BUILD — not for restaurants · "

// StatusTitle is the tray's first, disabled menu line.
func StatusTitle(paired, preview bool) string {
	s := "Not paired"
	if paired {
		s = "Ready: paired"
	}
	if preview {
		return previewLabel + s
	}
	return s
}

// EnsureInstalled copies self into dir\SimplrrBridge.exe, replacing an older
// copy, and returns the installed path. If self already is that file, it does
// nothing. The caller holds the single-instance lock first, so no running
// copy holds the target open.
func EnsureInstalled(self, dir string) (string, error) {
	target := filepath.Join(dir, ExeName)
	if samePath(self, target) {
		return target, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create install folder: %w", err)
	}
	src, err := os.Open(self)
	if err != nil {
		return "", fmt.Errorf("open running executable: %w", err)
	}
	defer src.Close()
	tmp := target + ".new"
	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
	if err != nil {
		return "", fmt.Errorf("write install copy: %w", err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		os.Remove(tmp)
		return "", fmt.Errorf("write install copy: %w", err)
	}
	if err := dst.Close(); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("write install copy: %w", err)
	}
	if err := os.Rename(tmp, target); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("replace installed copy: %w", err)
	}
	return target, nil
}

func samePath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if ea, err := filepath.EvalSymlinks(ca); err == nil {
		ca = ea
	}
	if eb, err := filepath.EvalSymlinks(cb); err == nil {
		cb = eb
	}
	return strings.EqualFold(ca, cb) // Windows paths are case-insensitive
}
