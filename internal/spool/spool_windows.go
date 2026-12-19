//go:build windows

package spool

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	printerEnumLocal       = 0x2
	printerEnumConnections = 0x4
)

var (
	// System directory only: the first run starts from Downloads, and a
	// planted winspool.drv there must never be loaded (CWE-427).
	winspool            = windows.NewLazySystemDLL("winspool.drv")
	procEnumPrinters    = winspool.NewProc("EnumPrintersW")
	procGetDefault      = winspool.NewProc("GetDefaultPrinterW")
	procOpenPrinter     = winspool.NewProc("OpenPrinterW")
	procClosePrinter    = winspool.NewProc("ClosePrinter")
	procStartDocPrinter = winspool.NewProc("StartDocPrinterW")
	procEndDocPrinter   = winspool.NewProc("EndDocPrinter")
	procStartPage       = winspool.NewProc("StartPagePrinter")
	procEndPage         = winspool.NewProc("EndPagePrinter")
	procWritePrinter    = winspool.NewProc("WritePrinter")
)

type printerInfo4 struct {
	PrinterName *uint16
	ServerName  *uint16
	Attributes  uint32
}

type docInfo1 struct {
	DocName    *uint16
	OutputFile *uint16
	Datatype   *uint16
}

// New returns the Windows spooler.
func New() Spooler { return winSpooler{} }

type winSpooler struct{}

func (winSpooler) List() ([]Printer, error) {
	flags := uintptr(printerEnumLocal | printerEnumConnections)
	var needed, returned uint32
	// The size probe fails with ERROR_INSUFFICIENT_BUFFER when printers exist
	// and succeeds with needed == 0 when there are none. Any other failure
	// (the Print Spooler service stopped) must be reported, not shown as
	// "no printers".
	r, _, err := procEnumPrinters.Call(flags, 0, 4, 0, 0, uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if r == 0 && !errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) {
		return nil, fmt.Errorf("EnumPrintersW (is the Print Spooler service running?): %w", err)
	}
	if needed == 0 {
		return []Printer{}, nil
	}
	var buf []byte
	for attempt := 0; ; attempt++ { // a printer may be added between calls
		buf = make([]byte, needed)
		r, _, err = procEnumPrinters.Call(flags, 0, 4, uintptr(unsafe.Pointer(&buf[0])), uintptr(needed),
			uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
		if r != 0 {
			break
		}
		if !errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) || attempt == 2 {
			return nil, fmt.Errorf("EnumPrintersW: %w", err)
		}
	}
	def := defaultPrinter()
	size := unsafe.Sizeof(printerInfo4{})
	out := make([]Printer, 0, returned)
	for i := uint32(0); i < returned; i++ {
		info := (*printerInfo4)(unsafe.Pointer(&buf[uintptr(i)*size]))
		name := utf16PtrToString(info.PrinterName)
		out = append(out, Printer{Name: name, Default: name == def})
	}
	return out, nil
}

func (winSpooler) Open(printer string) (Job, error) {
	name, err := syscall.UTF16PtrFromString(printer)
	if err != nil {
		return nil, err
	}
	var h syscall.Handle
	if r, _, e := procOpenPrinter.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&h)), 0); r == 0 {
		return nil, fmt.Errorf("OpenPrinterW: %w", e)
	}
	return &winJob{h: h}, nil
}

// winJob tracks what is open so Close can unwind it on any error path.
type winJob struct {
	h       syscall.Handle
	docOpen bool
	pgOpen  bool
}

func (j *winJob) StartDoc(name string) error {
	docName, _ := syscall.UTF16PtrFromString(name)
	raw, _ := syscall.UTF16PtrFromString("RAW")
	di := docInfo1{DocName: docName, Datatype: raw}
	if r, _, e := procStartDocPrinter.Call(uintptr(j.h), 1, uintptr(unsafe.Pointer(&di))); r == 0 {
		return fmt.Errorf("StartDocPrinterW: %w", e)
	}
	j.docOpen = true
	if r, _, e := procStartPage.Call(uintptr(j.h)); r == 0 {
		return fmt.Errorf("StartPagePrinter: %w", e)
	}
	j.pgOpen = true
	return nil
}

func (j *winJob) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	var written uint32
	r, _, e := procWritePrinter.Call(uintptr(j.h), uintptr(unsafe.Pointer(&p[0])), uintptr(len(p)), uintptr(unsafe.Pointer(&written)))
	if r == 0 {
		return int(written), fmt.Errorf("WritePrinter: %w", e)
	}
	return int(written), nil
}

func (j *winJob) EndDoc() error {
	if j.pgOpen {
		procEndPage.Call(uintptr(j.h))
		j.pgOpen = false
	}
	j.docOpen = false
	if r, _, e := procEndDocPrinter.Call(uintptr(j.h)); r == 0 {
		return fmt.Errorf("EndDocPrinter: %w", e)
	}
	return nil
}

// Close ends any page or document a failure left open, then closes the handle.
func (j *winJob) Close() error {
	if j.pgOpen {
		procEndPage.Call(uintptr(j.h))
		j.pgOpen = false
	}
	if j.docOpen {
		procEndDocPrinter.Call(uintptr(j.h))
		j.docOpen = false
	}
	if r, _, e := procClosePrinter.Call(uintptr(j.h)); r == 0 {
		return fmt.Errorf("ClosePrinter: %w", e)
	}
	return nil
}

func defaultPrinter() string {
	var n uint32 = 512
	buf := make([]uint16, n)
	if r, _, _ := procGetDefault.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func utf16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	var s []uint16
	for ptr := unsafe.Pointer(p); ; ptr = unsafe.Pointer(uintptr(ptr) + 2) {
		c := *(*uint16)(ptr)
		if c == 0 {
			break
		}
		s = append(s, c)
	}
	return syscall.UTF16ToString(s)
}
