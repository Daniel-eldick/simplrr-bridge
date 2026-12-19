// Package spool is the seam between the Bridge and the Windows print spooler.
//
// The real implementation (spool_windows.go) talks to winspool.drv. Tests use
// Fake, which can fail at any stage, so every delivery-certainty mapping in
// PROTOCOL.md is exercised without a printer.
package spool

import "errors"

// Printer is one installed Windows printer. Name is the stable id.
type Printer struct {
	Name    string `json:"name"`
	Default bool   `json:"default"`
	Status  string `json:"status"`
}

// Job is an open printer handle. Each copy is one StartDoc → Write → EndDoc.
type Job interface {
	StartDoc(name string) error
	Write(p []byte) (int, error)
	EndDoc() error
	Close() error
}

// Spooler lists printers and opens one for RAW printing.
type Spooler interface {
	List() ([]Printer, error)
	Open(printer string) (Job, error)
}

// ErrUnsupported is returned by the non-Windows spooler.
var ErrUnsupported = errors.New("printing is only supported on Windows")
