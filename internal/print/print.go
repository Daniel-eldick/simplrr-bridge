// Package print runs one RAW print job and reports how certain we are that
// it reached the printer. The certainty values are the same union as
// Simplrr's DeliveryCertainty (src/lib/printing/print-transport.ts).
package print

import (
	"errors"
	"fmt"

	"github.com/Daniel-eldick/simplrr-bridge/internal/spool"
)

// Delivery is how certain we are that the job reached the printer.
type Delivery string

const (
	// Submitted: every copy's bytes were written and every EndDoc succeeded.
	Submitted Delivery = "submitted"
	// NotSubmitted: nothing reached the spooler. Safe to print another way.
	NotSubmitted Delivery = "not_submitted"
	// Uncertain: something may have printed. Never retried automatically.
	Uncertain Delivery = "uncertain"
)

const (
	// MaxBody is 1 MiB. A receipt is ~2–8 KB.
	MaxBody = 1 << 20
	// MinCopies and MaxCopies mirror the Settings copies stepper.
	MinCopies = 1
	MaxCopies = 5
	docName   = "Simplrr receipt"
)

var (
	ErrCopies         = fmt.Errorf("copies must be between %d and %d", MinCopies, MaxCopies)
	ErrEmptyBody      = errors.New("empty print body")
	ErrTooLarge       = fmt.Errorf("print body larger than %d bytes", MaxBody)
	ErrUnknownPrinter = errors.New("unknown printer")
	ErrShortWrite     = errors.New("printer accepted only part of the job")
)

// Result is the outcome of Run.
type Result struct {
	Delivery Delivery
	Err      error
}

// Validate checks a job before any spooler call.
func Validate(body []byte, copies int) error {
	switch {
	case copies < MinCopies || copies > MaxCopies:
		return ErrCopies
	case len(body) == 0:
		return ErrEmptyBody
	case len(body) > MaxBody:
		return ErrTooLarge
	}
	return nil
}

// Run prints body to the named printer, copies times, stopping at the first
// failure. A failure before copy 1 starts is NotSubmitted; anything after the
// first copy has started is Uncertain, because paper may already be out.
func Run(sp spool.Spooler, printer string, body []byte, copies int) Result {
	printers, err := sp.List()
	if err != nil {
		return Result{NotSubmitted, fmt.Errorf("list printers: %w", err)}
	}
	if !hasPrinter(printers, printer) {
		return Result{NotSubmitted, fmt.Errorf("%w: %q", ErrUnknownPrinter, printer)}
	}
	job, err := sp.Open(printer)
	if err != nil {
		return Result{NotSubmitted, fmt.Errorf("open printer: %w", err)}
	}
	defer job.Close()

	for copy := 1; copy <= copies; copy++ {
		if err := job.StartDoc(docName); err != nil {
			if copy == 1 {
				return Result{NotSubmitted, fmt.Errorf("start document: %w", err)}
			}
			return Result{Uncertain, fmt.Errorf("start copy %d: %w", copy, err)}
		}
		n, err := job.Write(body)
		if err != nil {
			return Result{Uncertain, fmt.Errorf("write copy %d: %w", copy, err)}
		}
		if n != len(body) {
			return Result{Uncertain, fmt.Errorf("copy %d: %w (%d of %d bytes)", copy, ErrShortWrite, n, len(body))}
		}
		if err := job.EndDoc(); err != nil {
			return Result{Uncertain, fmt.Errorf("end copy %d: %w", copy, err)}
		}
	}
	return Result{Submitted, nil}
}

func hasPrinter(printers []spool.Printer, name string) bool {
	for _, p := range printers {
		if p.Name == name {
			return true
		}
	}
	return false
}
