package print

import (
	"bytes"
	"errors"
	"testing"

	"github.com/Daniel-eldick/simplrr-bridge/internal/spool"
)

var receipt = []byte("RECEIPT\n\x1dV\x01")

func fakeWithPrinter() *spool.Fake {
	return &spool.Fake{Printers: []spool.Printer{{Name: "XP-80", Default: true}}}
}

// Row 1-a: a valid job with 2 copies reaches the spooler as 2 complete documents.
func TestRun_TwoCopiesProduceTwoCompleteDocuments(t *testing.T) {
	f := fakeWithPrinter()
	res := Run(f, "XP-80", receipt, 2)
	if res.Delivery != Submitted {
		t.Fatalf("delivery = %q, want submitted (err %v)", res.Delivery, res.Err)
	}
	docs := f.Docs()
	if len(docs) != 2 {
		t.Fatalf("spooler got %d documents, want 2", len(docs))
	}
	for i, d := range docs {
		if !bytes.Equal(d, receipt) {
			t.Fatalf("document %d is %q, want the full receipt", i+1, d)
		}
	}
	if f.OpenHandles() != 0 {
		t.Fatalf("%d printer handles left open", f.OpenHandles())
	}
}

// Row 1-b: an unknown printer is refused before anything is sent.
func TestRun_UnknownPrinterIsNotSubmitted(t *testing.T) {
	f := fakeWithPrinter()
	res := Run(f, "Not-A-Printer", receipt, 1)
	if res.Delivery != NotSubmitted {
		t.Fatalf("delivery = %q, want not_submitted", res.Delivery)
	}
	if !errors.Is(res.Err, ErrUnknownPrinter) {
		t.Fatalf("err = %v, want ErrUnknownPrinter", res.Err)
	}
	if len(f.Docs()) != 0 {
		t.Fatal("an unknown printer still received a document")
	}
}

// Row 1-c and friends: the stage that fails decides how certain we are.
func TestRun_FailureStageDecidesCertainty(t *testing.T) {
	cases := []struct {
		name      string
		failAt    string
		failOnDoc int
		short     bool
		copies    int
		want      Delivery
	}{
		{"open fails", spool.StageOpen, 0, false, 1, NotSubmitted},
		{"1-c StartDoc fails on copy 1", spool.StageStartDoc, 1, false, 1, NotSubmitted},
		{"1-c2 StartDoc fails on copy 2 after copy 1 printed", spool.StageStartDoc, 2, false, 2, Uncertain},
		{"write fails", spool.StageWrite, 1, false, 1, Uncertain},
		{"1-d partial write", "", 0, true, 1, Uncertain},
		{"EndDoc fails", spool.StageEndDoc, 1, false, 1, Uncertain},
		{"listing printers fails", spool.StageList, 0, false, 1, NotSubmitted},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := fakeWithPrinter()
			f.FailAt, f.FailOnDoc, f.ShortWrite = tc.failAt, tc.failOnDoc, tc.short
			res := Run(f, "XP-80", receipt, tc.copies)
			if res.Delivery != tc.want {
				t.Fatalf("delivery = %q, want %q (err %v)", res.Delivery, tc.want, res.Err)
			}
			if res.Err == nil {
				t.Fatal("a failed job returned no error")
			}
			if f.OpenHandles() != 0 {
				t.Fatalf("%d printer handles left open after a failure", f.OpenHandles())
			}
		})
	}
}

// The first failure stops the job: no later copy is attempted.
func TestRun_StopsAtFirstFailure(t *testing.T) {
	f := fakeWithPrinter()
	f.FailAt, f.FailOnDoc = spool.StageEndDoc, 1
	Run(f, "XP-80", receipt, 3)
	if n := len(f.Docs()); n != 0 {
		t.Fatalf("%d documents completed after copy 1 failed, want 0", n)
	}
}

// Rows 1-e and 1-f, at the validation seam the API uses.
func TestValidate(t *testing.T) {
	big := make([]byte, MaxBody+1) // 1,048,577 B
	cases := []struct {
		name   string
		body   []byte
		copies int
		want   error
	}{
		{"ok", receipt, 1, nil},
		{"ok at 5 copies", receipt, 5, nil},
		{"ok at exactly 1 MiB", make([]byte, MaxBody), 1, nil},
		{"copies 0", receipt, 0, ErrCopies},
		{"copies 6", receipt, 6, ErrCopies},
		{"empty body", nil, 1, ErrEmptyBody},
		{"1,048,577 B body", big, 1, ErrTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := Validate(tc.body, tc.copies); !errors.Is(err, tc.want) {
				t.Fatalf("Validate = %v, want %v", err, tc.want)
			}
		})
	}
}
