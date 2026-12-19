//go:build !windows

package tray

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
)

// ErrAlreadyRunning means another copy holds the single-instance lock.
var ErrAlreadyRunning = errors.New("Simplrr Bridge is already running")

// Non-Windows builds exist only for development: no lock, no install, no tray.

func SingleInstance() (func(), error) { return func() {}, nil }

func DataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "SimplrrBridge"), nil
}

func SetAutostart(string) error { return nil }

func RegisterProtocol(string) error { return nil }

func Alert(msg string) { fmt.Fprintln(os.Stderr, msg) }

// Callbacks mirror the Windows tray's.
type Callbacks struct {
	Paired  func() bool
	Pair    func() (string, error)
	Unpair  func() error
	OnQuit  func()
	Version string
	Preview bool
}

// Run prints a pairing code once (dev convenience) and blocks until Ctrl+C.
func Run(cb Callbacks) {
	if code, err := cb.Pair(); err == nil {
		fmt.Fprintf(os.Stderr, "Simplrr Bridge %s (dev). Pairing code for the next 5 minutes: %s\n", cb.Version, code)
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	<-ch
	cb.OnQuit()
}
