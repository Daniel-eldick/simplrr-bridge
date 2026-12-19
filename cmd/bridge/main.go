// Command bridge is Simplrr Bridge: a small Windows program that lets the
// Simplrr web app print receipts silently, online or offline. Simplrr renders
// the receipt; the Bridge only sends the bytes to the printer.
//
// Release build:
//
//	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-H=windowsgui -X main.version=0.1.0" -o SimplrrBridge.exe ./cmd/bridge
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Daniel-eldick/simplrr-bridge/internal/api"
	"github.com/Daniel-eldick/simplrr-bridge/internal/joblog"
	"github.com/Daniel-eldick/simplrr-bridge/internal/pairing"
	"github.com/Daniel-eldick/simplrr-bridge/internal/server"
	"github.com/Daniel-eldick/simplrr-bridge/internal/spool"
	"github.com/Daniel-eldick/simplrr-bridge/internal/tray"
)

var version = "0.1.0-dev"

func main() {
	if err := run(); err != nil {
		tray.Alert(err.Error())
		os.Exit(1)
	}
}

func run() (err error) {
	// The lock comes first: a running copy keeps the installed .exe locked.
	release, err := tray.SingleInstance()
	if errors.Is(err, tray.ErrAlreadyRunning) {
		tray.Alert("Simplrr Bridge is already running. Look for its icon next to the clock.")
		return nil
	}
	if err != nil {
		return err
	}
	defer release()

	dir, err := tray.DataDir()
	if err != nil {
		return err
	}
	// The release build has no console: send error detail to bridge.log.
	if f, ferr := openErrorLog(dir); ferr == nil {
		defer f.Close()
		log.SetOutput(f)
		// Runs before the Close above (defers are last-in, first-out), so a
		// fatal start-up error is recorded, not only shown in a message box.
		defer func() {
			if err != nil {
				log.Printf("bridge stopped: %v", err)
			}
		}()
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	installed, err := tray.EnsureInstalled(self, dir)
	if err != nil {
		return err
	}
	if err := tray.SetAutostart(installed); err != nil {
		return err
	}
	// The simplrr-bridge: link is a convenience (it restarts a stopped Bridge
	// from Simplrr). Printing does not depend on it, so a failure here is
	// logged to bridge.log and start-up goes on; autostart above stays fatal
	// because without it the Bridge is gone after the next restart. The link
	// passes no arguments and main never reads os.Args.
	if err := tray.RegisterProtocol(installed); err != nil {
		log.Printf("could not register the simplrr-bridge: link: %v", err)
	}

	pm, err := pairing.New(filepath.Join(dir, "pairing.json"), time.Now)
	if err != nil {
		return err
	}
	if pm.RecoveredFromCorruptFile() {
		go tray.Alert("This PC's pairing was damaged (often by a power cut) and has been reset. Pair it again from the tray: Pair new device.")
	}
	jl, err := joblog.Open(dir)
	if err != nil {
		return err
	}
	defer jl.Close()

	cfg := server.DefaultConfig()
	ln, err := server.Listen(cfg)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler: api.Handler(api.Deps{
			Spooler: spool.New(), Pairing: pm, Log: jl,
			Origins: api.AllowedOrigins(), Hosts: server.AllowedHosts(cfg),
			Version: version,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	// One request per connection: a browser silently resends a request whose
	// reused keep-alive socket closed early, which here would mean duplicate
	// paper. Loopback connections are cheap.
	srv.SetKeepAlivesEnabled(false)
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()

	tray.Run(tray.Callbacks{
		Paired:  pm.Paired,
		Pair:    pm.Open,
		Unpair:  pm.Revoke,
		Version: version,
		Preview: api.PreviewBuild,
		OnQuit: func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			srv.Shutdown(ctx)
		},
	})
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// openErrorLog opens dir\bridge.log for appending. It starts afresh at launch
// once it passes 1 MiB (checked at start-up only; it holds rare error lines).
func openErrorLog(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "bridge.log")
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if fi, err := os.Stat(path); err == nil && fi.Size() > 1<<20 {
		flags |= os.O_TRUNC
	}
	return os.OpenFile(path, flags, 0o600)
}
