//go:build windows

package tray

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	mutexName = `Local\SimplrrBridge`
	runKey    = `Software\Microsoft\Windows\CurrentVersion\Run`
	runName   = "SimplrrBridge"
)

// ErrAlreadyRunning means another copy holds the single-instance lock.
var ErrAlreadyRunning = errors.New("Simplrr Bridge is already running")

// SingleInstance takes the per-session named mutex. Call it before touching
// disk: a running copy keeps the installed .exe locked.
func SingleInstance() (release func(), err error) {
	name, _ := windows.UTF16PtrFromString(mutexName)
	h, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(h)
		return nil, ErrAlreadyRunning
	}
	if err != nil {
		return nil, fmt.Errorf("single-instance lock: %w", err)
	}
	return func() { windows.CloseHandle(h) }, nil
}

// DataDir is %LOCALAPPDATA%\SimplrrBridge (install copy, pairing, job log).
func DataDir() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return "", errors.New("LOCALAPPDATA is not set")
	}
	return filepath.Join(base, "SimplrrBridge"), nil
}

// SetAutostart points the per-user Run entry at path (no admin needed).
func SetAutostart(path string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open Run key: %w", err)
	}
	defer k.Close()
	if err := k.SetStringValue(runName, RunValue(path)); err != nil {
		return fmt.Errorf("set Run entry: %w", err)
	}
	return nil
}

// protocolKey is the per-user (no admin) URL protocol that Simplrr's
// "Open Simplrr Bridge" link (simplrr-bridge:open) starts.
const protocolKey = `Software\Classes\simplrr-bridge`

// RegisterProtocol registers the simplrr-bridge: URL protocol under HKCU so a
// link in Simplrr can start the installed copy. The command is
// ProtocolCommand(path): the quoted path with no arguments.
func RegisterProtocol(path string) error {
	root, _, err := registry.CreateKey(registry.CURRENT_USER, protocolKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open protocol key: %w", err)
	}
	defer root.Close()
	if err := root.SetStringValue("", "URL:Simplrr Bridge"); err != nil {
		return fmt.Errorf("set protocol name: %w", err)
	}
	if err := root.SetStringValue("URL Protocol", ""); err != nil {
		return fmt.Errorf("set URL Protocol: %w", err)
	}
	cmd, _, err := registry.CreateKey(registry.CURRENT_USER, protocolKey+`\shell\open\command`, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open protocol command key: %w", err)
	}
	defer cmd.Close()
	if err := cmd.SetStringValue("", ProtocolCommand(path)); err != nil {
		return fmt.Errorf("set protocol command: %w", err)
	}
	return nil
}

var (
	user32      = windows.NewLazySystemDLL("user32.dll")
	messageBoxW = user32.NewProc("MessageBoxW")
)

const (
	mbIconInformation = 0x40
	mbSetForeground   = 0x10000
	mbTopmost         = 0x40000
)

// Alert shows a Windows message box in front of the browser. The release
// build has no console.
func Alert(msg string) {
	title, _ := windows.UTF16PtrFromString("Simplrr Bridge")
	text, _ := windows.UTF16PtrFromString(msg)
	messageBoxW.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), mbIconInformation|mbSetForeground|mbTopmost)
}
