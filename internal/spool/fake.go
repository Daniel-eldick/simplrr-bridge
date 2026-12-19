package spool

import (
	"errors"
	"sync"
)

// Stages where Fake can inject a failure.
const (
	StageList     = "list"
	StageOpen     = "open"
	StageStartDoc = "startdoc"
	StageWrite    = "write"
	StageEndDoc   = "enddoc"
)

// ErrInjected is the error Fake returns at the injected stage.
var ErrInjected = errors.New("injected spooler failure")

// Fake is an in-memory Spooler for tests. It counts every call so negative
// paths can assert the spooler was never touched.
type Fake struct {
	mu       sync.Mutex
	Printers []Printer
	// FailAt fails the named stage. FailOnDoc picks which document (1-based)
	// a StartDoc/Write/EndDoc failure applies to; 0 means every document.
	FailAt    string
	FailOnDoc int
	// ShortWrite makes Write report one byte fewer than it was given.
	ShortWrite bool
	// Hold, if set, makes Open close Entered (if set) and then wait until Hold
	// is closed, so a test can act while a job is inside the spooler.
	Hold, Entered chan struct{}

	calls   int
	docs    [][]byte
	handles int
}

// Calls is the number of calls made into the spooler, of any kind.
func (f *Fake) Calls() int { f.mu.Lock(); defer f.mu.Unlock(); return f.calls }

// Docs are the documents whose EndDoc succeeded, in order.
func (f *Fake) Docs() [][]byte { f.mu.Lock(); defer f.mu.Unlock(); return f.docs }

// OpenHandles is the number of opened jobs not yet closed.
func (f *Fake) OpenHandles() int { f.mu.Lock(); defer f.mu.Unlock(); return f.handles }

func (f *Fake) List() ([]Printer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.FailAt == StageList {
		return nil, ErrInjected
	}
	return append([]Printer(nil), f.Printers...), nil
}

func (f *Fake) Open(string) (Job, error) {
	if f.Hold != nil {
		if f.Entered != nil {
			close(f.Entered)
		}
		<-f.Hold
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.FailAt == StageOpen {
		return nil, ErrInjected
	}
	f.handles++
	return &fakeJob{f: f}, nil
}

type fakeJob struct {
	f   *Fake
	doc int
	buf []byte
}

func (j *fakeJob) failing(stage string) bool {
	return j.f.FailAt == stage && (j.f.FailOnDoc == 0 || j.f.FailOnDoc == j.doc)
}

func (j *fakeJob) StartDoc(string) error {
	j.f.mu.Lock()
	defer j.f.mu.Unlock()
	j.f.calls++
	j.doc++
	j.buf = nil
	if j.failing(StageStartDoc) {
		return ErrInjected
	}
	return nil
}

func (j *fakeJob) Write(p []byte) (int, error) {
	j.f.mu.Lock()
	defer j.f.mu.Unlock()
	j.f.calls++
	if j.failing(StageWrite) {
		return 0, ErrInjected
	}
	n := len(p)
	if j.f.ShortWrite && n > 0 {
		n--
	}
	j.buf = append(j.buf, p[:n]...)
	return n, nil
}

func (j *fakeJob) EndDoc() error {
	j.f.mu.Lock()
	defer j.f.mu.Unlock()
	j.f.calls++
	if j.failing(StageEndDoc) {
		return ErrInjected
	}
	j.f.docs = append(j.f.docs, j.buf)
	return nil
}

func (j *fakeJob) Close() error {
	j.f.mu.Lock()
	defer j.f.mu.Unlock()
	j.f.calls++
	j.f.handles--
	return nil
}
