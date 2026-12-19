// Package pairing binds this Bridge to one restaurant.
//
// A pairing code exists only after the owner clicks "Pair new device" in the
// tray (Open). It is 6 digits, lives 5 minutes and allows 5 tries. A correct
// code yields a 32-byte token; only its SHA-256 is stored, in pairing.json
// under %LOCALAPPDATA%\SimplrrBridge.
package pairing

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// CodeTTL is how long a pairing code stays valid.
	CodeTTL = 5 * time.Minute
	// MaxAttempts is how many codes may be tried before the window closes.
	MaxAttempts = 5
	// MinReuse: a second "Pair new device" click shows the same code only if
	// at least this much time is left; otherwise it opens a fresh window.
	MinReuse   = time.Minute
	tokenBytes = 32
)

var (
	ErrNoWindow     = errors.New("no pairing window is open")
	ErrExpired      = errors.New("pairing code expired")
	ErrBadCode      = errors.New("wrong pairing code")
	ErrNoRestaurant = errors.New("restaurantId is required")
	ErrNotBound     = errors.New("this token is not the current pairing")
)

// Binding is what pairing.json holds. Never the raw token.
type Binding struct {
	TokenHash    string    `json:"tokenHash"`
	RestaurantID string    `json:"restaurantId"`
	CreatedAt    time.Time `json:"createdAt"`
}

type window struct {
	code     string
	expires  time.Time
	attempts int
}

// Manager is safe for concurrent use.
type Manager struct {
	// admit orders printing against binding changes: a print holds it shared
	// from its final token check to its last spooler call (Admit); Pair and
	// Revoke hold it exclusively. So once Revoke returns, no job admitted
	// under the old binding can still start, and none is admitted after.
	admit   sync.RWMutex
	mu      sync.Mutex
	path    string
	now     func() time.Time
	binding *Binding
	win     *window
	// recovered is true when a corrupt pairing.json was set aside at start.
	recovered bool
}

// New loads an existing binding from path, if there is one. A corrupt file
// (for example zeros after a power cut) is renamed to pairing.json.corrupt and
// the Bridge starts unpaired, so the owner can pair again instead of the
// Bridge refusing to start at every login.
func New(path string, now func() time.Time) (*Manager, error) {
	m := &Manager{path: path, now: now}
	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return m, nil
	case err != nil:
		return nil, fmt.Errorf("read pairing file: %w", err)
	}
	var b Binding
	if err := json.Unmarshal(raw, &b); err != nil || b.TokenHash == "" || b.RestaurantID == "" {
		// Keep the evidence if we can; start unpaired either way. The next
		// pairing overwrites the file through tmp + rename once any lock clears.
		if err := os.Rename(path, path+".corrupt"); err != nil {
			log.Printf("set aside corrupt pairing file: %v", err)
		}
		m.recovered = true
		return m, nil
	}
	m.binding = &b
	return m, nil
}

// RecoveredFromCorruptFile reports whether New set aside a corrupt pairing file.
func (m *Manager) RecoveredFromCorruptFile() bool { return m.recovered }

// Open starts a 5-minute pairing window and returns its code. While the open
// window has at least MinReuse left it returns that same code, so a code
// already on screen keeps working; otherwise it starts a fresh window.
// Called only from the tray.
func (m *Manager) Open() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.win != nil && m.win.expires.Sub(m.now()) >= MinReuse {
		return m.win.code, nil
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("generate pairing code: %w", err)
	}
	code := fmt.Sprintf("%06d", n.Int64())
	m.win = &window{code: code, expires: m.now().Add(CodeTTL)}
	return code, nil
}

// Code returns the open window's code, for the tray to show.
func (m *Manager) Code() (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.win == nil || m.now().After(m.win.expires) {
		return "", false
	}
	return m.win.code, true
}

// Admit re-checks token against the current binding for restaurantID right
// before printing. If it still matches, the binding cannot change until
// release is called; call it after the last spooler call.
func (m *Manager) Admit(token, restaurantID string) (release func(), ok bool) {
	m.admit.RLock()
	rid, ok := m.Verify(token)
	if !ok || rid != restaurantID {
		m.admit.RUnlock()
		return nil, false
	}
	return m.admit.RUnlock, true
}

// Pair exchanges a pairing code for a device token bound to restaurantID.
func (m *Manager) Pair(code, restaurantID string) (string, error) {
	restaurantID = strings.TrimSpace(restaurantID)
	m.admit.Lock() // wait for admitted prints; admit none while rebinding
	defer m.admit.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.win == nil {
		return "", ErrNoWindow
	}
	if m.now().After(m.win.expires) {
		m.win = nil
		return "", ErrExpired
	}
	if subtle.ConstantTimeCompare([]byte(code), []byte(m.win.code)) != 1 {
		m.win.attempts++
		if m.win.attempts >= MaxAttempts {
			m.win = nil
		}
		return "", ErrBadCode
	}
	if restaurantID == "" {
		return "", ErrNoRestaurant
	}

	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	b := &Binding{TokenHash: hash(token), RestaurantID: restaurantID, CreatedAt: m.now().UTC()}
	if err := m.save(b); err != nil {
		return "", err
	}
	m.binding, m.win = b, nil
	return token, nil
}

// Verify returns the bound restaurant if token is the current device token.
func (m *Manager) Verify(token string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.binding == nil || token == "" {
		return "", false
	}
	if subtle.ConstantTimeCompare([]byte(hash(token)), []byte(m.binding.TokenHash)) != 1 {
		return "", false
	}
	return m.binding.RestaurantID, true
}

// Paired reports whether a binding exists.
func (m *Manager) Paired() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.binding != nil
}

// Revoke removes the binding; the token stops working at once. The file goes
// first: if it cannot be removed, nothing changes, so a restart can never
// bring back a token the owner thought was revoked.
//
// Revoke is unconditional: it is the tray's Unpair, used by the owner at the
// PC. Requests from the web app use RevokeToken.
func (m *Manager) Revoke() error {
	m.admit.Lock() // wait for admitted prints; admit none while revoking
	defer m.admit.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.revokeLocked()
}

// RevokeToken revokes the binding only if token is still its token, checked
// inside the same exclusive section that removes it. So an unpair request
// that waited behind a re-pair can never remove the new restaurant's binding.
func (m *Manager) RevokeToken(token string) error {
	m.admit.Lock()
	defer m.admit.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.binding == nil || token == "" || subtle.ConstantTimeCompare([]byte(hash(token)), []byte(m.binding.TokenHash)) != 1 {
		return ErrNotBound
	}
	return m.revokeLocked()
}

// revokeLocked deletes the file, then forgets the binding. Callers hold admit and mu.
func (m *Manager) revokeLocked() error {
	if err := os.Remove(m.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove pairing file: %w", err)
	}
	m.binding = nil
	return nil
}

func (m *Manager) save(b *Binding) error {
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(m.path), 0o700); err != nil {
		return fmt.Errorf("create pairing dir: %w", err)
	}
	// Write, flush to disk, then rename, so a power cut leaves either the old
	// file or the complete new one.
	tmp := m.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("write pairing file: %w", err)
	}
	if _, err := f.Write(raw); err != nil {
		f.Close()
		return fmt.Errorf("write pairing file: %w", err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return fmt.Errorf("flush pairing file: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("write pairing file: %w", err)
	}
	if err := os.Rename(tmp, m.path); err != nil {
		return fmt.Errorf("save pairing file: %w", err)
	}
	return nil
}

func hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
