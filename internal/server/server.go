// Package server owns where the Bridge listens. It binds 127.0.0.1 only and
// never falls back to another port: Simplrr's CSP and the adapter both pin
// http://127.0.0.1:17777.
package server

import (
	"errors"
	"fmt"
	"net"
	"strconv"
)

// Port is the one port the Bridge uses.
const Port = 17777

// ErrPortInUse means another program already holds the port.
var ErrPortInUse = errors.New("port in use")

// Config is the listen configuration.
type Config struct{ Port int }

// DefaultConfig is the shipped configuration.
func DefaultConfig() Config { return Config{Port: Port} }

// ListenAddr is the loopback address the Bridge binds.
func ListenAddr(cfg Config) string {
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.Port))
}

// AllowedHosts are the Host header values a request may carry
// (a different Host means DNS rebinding).
func AllowedHosts(cfg Config) []string {
	p := strconv.Itoa(cfg.Port)
	return []string{"127.0.0.1:" + p, "localhost:" + p}
}

// Listen binds ListenAddr(cfg). If the port is taken it returns ErrPortInUse
// with a message staff can read; it never tries another port.
func Listen(cfg Config) (net.Listener, error) {
	ln, err := net.Listen("tcp", ListenAddr(cfg))
	if err != nil {
		if isAddrInUse(err) {
			return nil, fmt.Errorf("%w: port %d in use by another program; close it and start Simplrr Bridge again", ErrPortInUse, cfg.Port)
		}
		return nil, fmt.Errorf("listen on %s: %w", ListenAddr(cfg), err)
	}
	return ln, nil
}
