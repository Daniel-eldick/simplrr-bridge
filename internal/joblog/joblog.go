// Package joblog keeps an append-only JSONL record of print jobs in
// %LOCALAPPDATA%\SimplrrBridge\jobs.log. It never stores receipt bytes:
// they carry customer names and phone numbers.
package joblog

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// MaxBytes is the size at which jobs.log rotates to jobs.log.1 (5 MiB).
// Exactly two files are kept. If rotation is blocked, jobs.log keeps growing
// to at most 2 × MaxBytes rather than lose records.
const MaxBytes = 5 << 20

const (
	fileName    = "jobs.log"
	rotatedName = "jobs.log.1"
)

// Entry is one print job. Do not add a field that could hold receipt bytes.
type Entry struct {
	JobID    string    `json:"jobId"`
	At       time.Time `json:"at"`
	Printer  string    `json:"printer"`
	Bytes    int       `json:"bytes"`
	Copies   int       `json:"copies"`
	Delivery string    `json:"delivery"`
	Error    string    `json:"error,omitempty"`
}

// Log is safe for concurrent use.
type Log struct {
	mu   sync.Mutex
	dir  string
	f    *os.File
	size int64
}

// Open creates dir if needed and opens jobs.log for appending.
func Open(dir string) (*Log, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create log dir: %w", err)
	}
	l := &Log{dir: dir}
	if err := l.openCurrent(); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *Log) openCurrent() error {
	f, err := os.OpenFile(filepath.Join(l.dir, fileName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open job log: %w", err)
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return fmt.Errorf("stat job log: %w", err)
	}
	l.f, l.size = f, fi.Size()
	return nil
}

// Append writes one entry, rotating first if it would push jobs.log past MaxBytes.
func (l *Log) Append(e Entry) error {
	_, err := l.append(e)
	return err
}

func (l *Log) append(e Entry) (int, error) {
	line, err := json.Marshal(e)
	if err != nil {
		return 0, err
	}
	line = append(line, '\n')

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil { // a previous rotation could not reopen the file
		if err := l.openCurrent(); err != nil {
			return 0, err
		}
	}
	if l.size > 0 && l.size+int64(len(line)) > MaxBytes {
		// If rotation fails, keep writing to jobs.log (it overshoots a little)
		// rather than lose the record, up to a hard cap of 2 × MaxBytes.
		if err := l.rotate(); err != nil {
			if l.f == nil || l.size+int64(len(line)) > 2*MaxBytes {
				return 0, err
			}
			log.Printf("job log rotation failed, still writing to %s: %v", fileName, err)
		}
	}
	n, err := l.f.Write(line)
	l.size += int64(n)
	return n, err
}

// rotate moves jobs.log to jobs.log.1. On failure l.f is either the reopened
// jobs.log or nil (append reopens it next time); it is never a closed file.
func (l *Log) rotate() error {
	err := l.f.Close()
	l.f = nil
	if err != nil {
		return fmt.Errorf("close job log: %w", err)
	}
	// os.Rename replaces an existing jobs.log.1, so at most two files exist.
	renameErr := os.Rename(filepath.Join(l.dir, fileName), filepath.Join(l.dir, rotatedName))
	if err := l.openCurrent(); err != nil {
		return fmt.Errorf("reopen job log: %w", err)
	}
	if renameErr != nil {
		return fmt.Errorf("rotate job log: %w", renameErr)
	}
	return nil
}

// Entries reads the current jobs.log (not the rotated file).
func (l *Log) Entries() ([]Entry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := os.Open(filepath.Join(l.dir, fileName))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Entry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), MaxBytes)
	for sc.Scan() {
		var e Entry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("corrupt job log line: %w", err)
		}
		out = append(out, e)
	}
	return out, sc.Err()
}

// Close closes the log file.
func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	return l.f.Close()
}
