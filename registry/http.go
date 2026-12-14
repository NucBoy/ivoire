package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed src/account.html
var accountHTML []byte

//go:embed src/account.client.js
var accountJS []byte

const (
	sessionCookie = "__Host-ivoire"
	maxBody       = 32768
)

var (
	chartPath   = regexp.MustCompile(`^/charts/[0-9a-f]{64}\.ireal$`)
	bearerToken = regexp.MustCompile(`(?i)^Bearer ([0-9a-f]{64})$`)
	cookieToken = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type rejection int

func (e rejection) Error() string { return http.StatusText(int(e)) }

type reply struct {
	status   int
	json     any
	text     string
	secret   string
	lifetime time.Duration
	clear    bool
	email    string
	code     string
}

type accountState struct {
	Kind  string `json:"kind"`
	Email string `json:"email,omitempty"`
	Keys  *int   `json:"keys,omitempty"`
}

func signedIn(kind, address, secret string, count int, lifetime time.Duration) reply {
	return reply{
		json:   accountState{Kind: kind, Email: address, Keys: &count},
		secret: secret, lifetime: lifetime,
	}
}

func signedOut() reply {
	return reply{json: accountState{Kind: "guest"}, clear: true}
}

func reject(w http.ResponseWriter, status int) {
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	w.WriteHeader(status)
}

func (s *registry) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	headers := w.Header()
	headers.Set("Cache-Control", "private, no-store")
	headers.Set("X-Content-Type-Options", "nosniff")
	headers.Set("Referrer-Policy", "no-referrer")
	headers.Set("Cross-Origin-Resource-Policy", "same-origin")
	headers.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")

	path := r.URL.Path
	if r.URL.IsAbs() || r.URL.EscapedPath() != path {
		reject(w, 404)
		return
	}
	get := r.Method == http.MethodGet
	// Nomad probes the allocation address without the public Host.
	if get && path == "/health" && r.RequestURI == path {
		s.serveHealth(w, r)
		return
	}
	if !strings.EqualFold(r.Host, s.host) {
		reject(w, 404)
		return
	}
	if get && (path == "/" || path == "/activate") {
		headers.Set("Content-Type", "text/html; charset=utf-8")
		w.Write(accountHTML)
		return
	}
	if r.RequestURI != path {
		reject(w, 404)
		return
	}
	if get && path == "/account.js" {
		headers.Set("Content-Type", "text/javascript; charset=utf-8")
		w.Write(accountJS)
		return
	}
	if get && path == "/index.tsv" {
		s.serveAsset(w, "index.tsv", "text/tab-separated-values; charset=utf-8")
		return
	}

	chart := get && chartPath.MatchString(path)
	native := chart || path == "/session" && r.Method == http.MethodDelete ||
		r.Method == http.MethodPost && (path == "/device/start" || path == "/device/poll")
	browser := r.Method == http.MethodPost && browserAction(path)
	if !native && !browser {
		reject(w, 404)
		return
	}

	origins := r.Header.Values("Origin")
	var data map[string]json.RawMessage
	if native {
		if len(origins) != 0 {
			reject(w, 403)
			return
		}
		if r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
			reject(w, 400)
			return
		}
	} else {
		types := r.Header.Values("Content-Type")
		if len(origins) != 1 || origins[0] != s.cfg.origin || len(types) != 1 || types[0] != "application/json" {
			reject(w, 403)
			return
		}
		var status int
		data, status = readJSON(w, r)
		if status != 0 {
			reject(w, status)
			return
		}
	}
	ip := s.clientIP(r)
	result, err := s.change(r.Context(), func(tx *accountTx) (reply, error) {
		if native {
			return tx.native(r, ip)
		}
		return tx.browser(r, ip, data)
	})
	if err != nil {
		var status rejection
		if errors.As(err, &status) {
			reject(w, int(status))
		} else {
			reject(w, 503)
		}
		return
	}
	if result.email != "" {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		err := s.mail(ctx, result.email, result.code)
		cancel()
		if err != nil {
			// A send can fail after acceptance. Invalidate its proof even if the request ended.
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
			defer cancel()
			s.db.ExecContext(ctx, `DELETE FROM sessions WHERE hash = ?`, digest(result.secret))
			reject(w, 503)
			return
		}
	}
	if chart {
		s.serveAsset(w, path[1:], "application/octet-stream")
		return
	}
	writeReply(w, result)
}

func browserAction(path string) bool {
	switch path {
	case "/account", "/email", "/verify", "/options", "/passkey", "/approve", "/logout", "/revoke":
		return true
	}
	return false
}

func readJSON(w http.ResponseWriter, r *http.Request) (map[string]json.RawMessage, int) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return nil, 413
	}
	var data map[string]json.RawMessage
	if err != nil || json.Unmarshal(body, &data) != nil || data == nil {
		return nil, 400
	}
	return data, 0
}

func clientBearer(r *http.Request) string {
	headers := r.Header.Values("Authorization")
	if len(headers) == 1 {
		if parts := bearerToken.FindStringSubmatch(headers[0]); parts != nil {
			return parts[1]
		}
	}
	return ""
}

func clientCookie(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || !cookieToken.MatchString(cookie.Value) {
		return ""
	}
	return cookie.Value
}

func (s *registry) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "unknown"
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	peer = peer.WithZone("").Unmap()
	if s.cfg.trustedProxy.IsValid() && peer == s.cfg.trustedProxy {
		headers := r.Header.Values("X-Real-IP")
		if len(headers) == 1 {
			if ip, err := netip.ParseAddr(headers[0]); err == nil && ip.Zone() == "" {
				return ip.Unmap().String()
			}
		}
	}
	return peer.String()
}

func (s *registry) serveHealth(w http.ResponseWriter, r *http.Request) {
	file, _, err := s.openAsset("index.tsv")
	if err != nil {
		reject(w, http.StatusServiceUnavailable)
		return
	}
	var first [1]byte
	_, err = io.ReadFull(file, first[:])
	file.Close()
	if err != nil || len(readEmailToken()) == 0 {
		reject(w, http.StatusServiceUnavailable)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	// Read a registry table so the check reaches the database file.
	var hasAccounts bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts)`).Scan(&hasAccounts); err != nil {
		reject(w, http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *registry) openAsset(path string) (*os.File, int64, error) {
	root, err := os.OpenRoot(s.cfg.data)
	if err != nil {
		return nil, 0, err
	}
	defer root.Close()
	info, err := root.Stat(path)
	if err != nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, os.ErrInvalid
	}
	file, err := root.Open(path)
	if err != nil {
		return nil, 0, err
	}
	info, err = file.Stat()
	if err != nil {
		file.Close()
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		file.Close()
		return nil, 0, os.ErrInvalid
	}
	return file, info.Size(), nil
}

func (s *registry) serveAsset(w http.ResponseWriter, path, kind string) {
	file, size, err := s.openAsset(path)
	if err != nil {
		reject(w, 404)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	io.CopyN(w, file, size)
}

func writeReply(w http.ResponseWriter, result reply) {
	if result.json != nil {
		data, err := json.Marshal(result.json)
		if err != nil {
			reject(w, 503)
			return
		}
		if result.secret != "" || result.clear {
			w.Header().Set("Set-Cookie", sessionCookie+"="+result.secret+
				"; Path=/; HttpOnly; Secure; SameSite=Strict; Max-Age="+
				strconv.FormatInt(int64(result.lifetime/time.Second), 10))
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
		return
	}
	if result.status != 0 {
		w.WriteHeader(result.status)
		return
	}
	w.Header().Set("Content-Type", "text/plain;charset=UTF-8")
	io.Copy(w, strings.NewReader(result.text))
}

func (s *registry) change(ctx context.Context, action func(*accountTx) (reply, error)) (reply, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return reply{}, err
	}
	defer tx.Rollback()
	result, err := action(&accountTx{tx: tx, ctx: ctx, registry: s, now: s.now()})
	// A rejected attempt still consumes rate limits and one-use challenges.
	var status rejection
	if err != nil && !errors.As(err, &status) {
		return reply{}, err
	}
	if commitErr := tx.Commit(); commitErr != nil {
		return reply{}, commitErr
	}
	return result, err
}

type accountTx struct {
	*registry
	tx  *sql.Tx
	ctx context.Context
	now time.Time
}

func (t *accountTx) exec(query string, args ...any) error {
	_, err := t.tx.ExecContext(t.ctx, query, args...)
	return err
}

func (t *accountTx) row(query string, args ...any) *sql.Row {
	return t.tx.QueryRowContext(t.ctx, query, args...)
}

func (t *accountTx) changed(query string, args ...any) (bool, error) {
	result, err := t.tx.ExecContext(t.ctx, query, args...)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count != 0, err
}

func stringValue(data map[string]json.RawMessage, key string) string {
	var value string
	if json.Unmarshal(data[key], &value) != nil {
		return ""
	}
	return value
}
