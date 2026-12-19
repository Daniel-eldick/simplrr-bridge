// Package api is the Bridge's HTTP surface (PROTOCOL.md, /v1).
//
// Every request passes, in order: Host is loopback:17777 (DNS rebinding) →
// Origin is on the exact allowlist → (for everything but health, pair and
// preflight) a valid device token → (for print) the restaurant header matches
// the token's binding. A refusal never reaches the spooler.
package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Daniel-eldick/simplrr-bridge/internal/joblog"
	"github.com/Daniel-eldick/simplrr-bridge/internal/pairing"
	"github.com/Daniel-eldick/simplrr-bridge/internal/print"
	"github.com/Daniel-eldick/simplrr-bridge/internal/spool"
)

const (
	allowHeaders = "Authorization, X-Simplrr-Restaurant, Content-Type"
	allowMethods = "GET, POST, DELETE"
	maxPairBody  = 4 << 10
)

// Deps are the Handler's collaborators.
type Deps struct {
	Spooler spool.Spooler
	Pairing *pairing.Manager
	Log     *joblog.Log
	Origins []string
	Hosts   []string
	Version string
}

type handler struct{ Deps }

// Handler returns the Bridge's HTTP handler.
func Handler(d Deps) http.Handler { return &handler{d} }

// refusal is the body of every non-2xx response, so the adapter can always
// read a delivery value.
type refusal struct {
	Delivery print.Delivery `json:"delivery"`
	Error    string         `json:"error"`
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Bridge-Version", h.Version)
	w.Header().Set("Cache-Control", "no-store") // the pair response carries the token

	if !slices.Contains(h.Hosts, r.Host) {
		refuse(w, http.StatusForbidden, "host not allowed")
		return
	}
	origin := r.Header.Get("Origin")
	if origin == "" || !slices.Contains(h.Origins, origin) {
		refuse(w, http.StatusForbidden, "origin not allowed")
		return
	}
	// From here on the origin is allowed: every response, including errors,
	// carries the exact ACAO, or the browser hides it from the page.
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Vary", "Origin")

	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", allowMethods)
		w.Header().Set("Access-Control-Allow-Headers", allowHeaders)
		w.Header().Set("Access-Control-Max-Age", "600")
		w.WriteHeader(http.StatusNoContent)
		return
	}

	switch r.Method + " " + r.URL.Path {
	case "GET /v1/health":
		writeJSON(w, http.StatusOK, map[string]any{"version": h.Version, "paired": h.Pairing.Paired()})
	case "POST /v1/pair":
		h.pair(w, r)
	case "GET /v1/status":
		if rid, ok := h.auth(w, r); ok {
			h.status(w, rid)
		}
	case "DELETE /v1/pair":
		if _, ok := h.auth(w, r); ok {
			// Re-checked under the revoke lock: this request may have waited
			// behind a re-pair to another restaurant.
			token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			switch err := h.Pairing.RevokeToken(token); {
			case errors.Is(err, pairing.ErrNotBound):
				refuse(w, http.StatusUnauthorized, "this device token is no longer the current pairing")
			case err != nil:
				internalError(w, "could not unpair this PC; restart Simplrr Bridge and try again", err)
			default:
				w.WriteHeader(http.StatusNoContent)
			}
		}
	case "GET /v1/printers":
		if _, ok := h.auth(w, r); ok {
			h.printers(w)
		}
	case "POST /v1/print":
		if rid, ok := h.auth(w, r); ok {
			h.print(w, r, rid)
		}
	default:
		refuse(w, http.StatusNotFound, "no such endpoint")
	}
}

// auth checks the bearer token and returns the bound restaurant.
func (h *handler) auth(w http.ResponseWriter, r *http.Request) (string, bool) {
	token, found := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	rid, ok := h.Pairing.Verify(token)
	if !found || !ok {
		refuse(w, http.StatusUnauthorized, "missing or invalid device token")
		return "", false
	}
	return rid, true
}

func (h *handler) pair(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code         string `json:"code"`
		RestaurantID string `json:"restaurantId"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxPairBody)).Decode(&in); err != nil {
		refuse(w, http.StatusBadRequest, "body must be {code, restaurantId}")
		return
	}
	token, err := h.Pairing.Pair(in.Code, in.RestaurantID)
	switch {
	case errors.Is(err, pairing.ErrNoRestaurant):
		refuse(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, pairing.ErrNoWindow), errors.Is(err, pairing.ErrExpired), errors.Is(err, pairing.ErrBadCode):
		refuse(w, http.StatusUnauthorized, err.Error())
	case err != nil:
		internalError(w, "could not save the pairing", err)
	default:
		writeJSON(w, http.StatusOK, map[string]string{"token": token})
	}
}

func (h *handler) status(w http.ResponseWriter, rid string) {
	ps, err := h.Spooler.List()
	if err != nil { // a stopped spooler must not look like "no default printer"
		refuse(w, http.StatusBadGateway, "list printers: "+err.Error())
		return
	}
	printer := ""
	for _, p := range ps {
		if p.Default {
			printer = p.Name
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"version": h.Version, "restaurantId": rid, "printer": printer})
}

func (h *handler) printers(w http.ResponseWriter) {
	ps, err := h.Spooler.List()
	if err != nil {
		refuse(w, http.StatusBadGateway, "list printers: "+err.Error())
		return
	}
	if ps == nil {
		ps = []spool.Printer{}
	}
	writeJSON(w, http.StatusOK, ps)
}

func (h *handler) print(w http.ResponseWriter, r *http.Request, rid string) {
	if r.Header.Get("X-Simplrr-Restaurant") != rid {
		refuse(w, http.StatusForbidden, "this Bridge is paired to a different restaurant")
		return
	}
	printer := r.URL.Query().Get("printer")
	if printer == "" {
		refuse(w, http.StatusBadRequest, "printer is required")
		return
	}
	copies := 1
	if c := r.URL.Query().Get("copies"); c != "" {
		n, err := strconv.Atoi(c)
		if err != nil {
			refuse(w, http.StatusBadRequest, print.ErrCopies.Error())
			return
		}
		copies = n
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, print.MaxBody+1))
	if err != nil {
		refuse(w, http.StatusBadRequest, "read body: "+err.Error())
		return
	}
	if err := print.Validate(body, copies); err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, print.ErrTooLarge) {
			code = http.StatusRequestEntityTooLarge
		}
		refuse(w, code, err.Error())
		return
	}

	// The body may have taken seconds to arrive: re-check the token against
	// the binding now, and hold the binding steady until the job is spooled.
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	release, ok := h.Pairing.Admit(token, rid)
	if !ok {
		refuse(w, http.StatusUnauthorized, "this device was unpaired while the job was uploading")
		return
	}
	// The deferred release also runs if the spooler code panics, so a crash
	// mid-print can never leave Pair and Revoke blocked until a restart.
	res := func() print.Result {
		defer release()
		return print.Run(h.Spooler, printer, body, copies)
	}()
	h.record(printer, len(body), copies, res)
	switch {
	case res.Delivery == print.Submitted:
		writeJSON(w, http.StatusOK, map[string]print.Delivery{"delivery": res.Delivery})
	case errors.Is(res.Err, print.ErrUnknownPrinter):
		writeJSON(w, http.StatusNotFound, refusal{res.Delivery, res.Err.Error()})
	default:
		writeJSON(w, http.StatusBadGateway, refusal{res.Delivery, res.Err.Error()})
	}
}

func (h *handler) record(printer string, size, copies int, res print.Result) {
	e := joblog.Entry{JobID: jobID(), At: time.Now().UTC(), Printer: printer, Bytes: size, Copies: copies, Delivery: string(res.Delivery)}
	if res.Err != nil {
		e.Error = res.Err.Error()
	}
	if err := h.Log.Append(e); err != nil {
		log.Printf("job log write failed: %v", err)
	}
}

func jobID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// internalError logs the detail locally and tells the page only msg: error
// text from the file system carries the Windows user name in its paths.
func internalError(w http.ResponseWriter, msg string, err error) {
	log.Printf("%s: %v", msg, err)
	refuse(w, http.StatusInternalServerError, msg)
}

func refuse(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, refusal{print.NotSubmitted, msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
