//go:build windows

package server

import (
	"errors"
	"syscall"
)

// wsaeaddrinuse is WSAEADDRINUSE; Go reports Windows socket errors as raw Errno.
const wsaeaddrinuse = syscall.Errno(10048)

func isAddrInUse(err error) bool { return errors.Is(err, wsaeaddrinuse) }
