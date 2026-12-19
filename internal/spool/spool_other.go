//go:build !windows

package spool

// New returns a spooler that refuses everything; the Bridge prints on Windows only.
func New() Spooler { return unsupported{} }

type unsupported struct{}

func (unsupported) List() ([]Printer, error) { return nil, ErrUnsupported }
func (unsupported) Open(string) (Job, error) { return nil, ErrUnsupported }
