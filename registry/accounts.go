package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	deviceLifetime    = 10 * time.Minute
	otpLifetime       = 10 * time.Minute
	mfaLifetime       = 5 * time.Minute
	challengeLifetime = 2 * time.Minute
	webLifetime       = time.Hour
	appLifetime       = 30 * 24 * time.Hour
	deviceAlphabet    = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
)

const schema = `
	CREATE TABLE IF NOT EXISTS accounts (email TEXT PRIMARY KEY, handle TEXT UNIQUE NOT NULL);
	CREATE TABLE IF NOT EXISTS keys (id BLOB PRIMARY KEY NOT NULL, email TEXT NOT NULL, credential BLOB NOT NULL);
	CREATE INDEX IF NOT EXISTS keys_email ON keys(email);
	CREATE TABLE IF NOT EXISTS sessions (
		hash TEXT PRIMARY KEY, email TEXT NOT NULL, kind TEXT NOT NULL, expires INTEGER NOT NULL,
		proof TEXT NOT NULL DEFAULT '', tries INTEGER NOT NULL DEFAULT 0, challenge BLOB, deadline INTEGER NOT NULL DEFAULT 0
	);
	CREATE INDEX IF NOT EXISTS sessions_email ON sessions(email);
	CREATE INDEX IF NOT EXISTS sessions_expiry ON sessions(expires);
	CREATE TABLE IF NOT EXISTS devices (hash TEXT PRIMARY KEY, code TEXT UNIQUE NOT NULL, email TEXT, expires INTEGER NOT NULL);
	CREATE INDEX IF NOT EXISTS devices_email ON devices(email);
	CREATE INDEX IF NOT EXISTS devices_expiry ON devices(expires);
	CREATE TABLE IF NOT EXISTS limits (bucket TEXT PRIMARY KEY, count INTEGER NOT NULL, expires INTEGER NOT NULL);
	CREATE INDEX IF NOT EXISTS limits_expiry ON limits(expires);
`

var (
	emailPattern      = regexp.MustCompile(`^[a-zA-Z0-9_+.-]{1,64}@[a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)+$`)
	otpPattern        = regexp.MustCompile(`^[0-9]{8}$`)
	deviceCodePattern = regexp.MustCompile(`^[A-Z0-9]{8}$`)
)

type session struct {
	email     string
	kind      string
	proof     string
	tries     int
	challenge []byte
	deadline  int64
	expires   int64
}

func token() string {
	var bytes [32]byte
	rand.Read(bytes[:])
	return hex.EncodeToString(bytes[:])
}

func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func (t *accountTx) limit(bucket string, max int, lifetime time.Duration) error {
	updated, err := t.changed(`
		INSERT INTO limits VALUES (?, 1, ?)
		ON CONFLICT(bucket) DO UPDATE SET
			count = CASE WHEN expires <= ? THEN 1 ELSE count + 1 END,
			expires = CASE WHEN expires <= ? THEN excluded.expires ELSE expires END
		WHERE expires <= ? OR count < ?
	`, bucket, t.now.Add(lifetime).UnixMilli(), t.now.UnixMilli(), t.now.UnixMilli(), t.now.UnixMilli(), max)
	if err != nil {
		return err
	}
	if !updated {
		return rejection(429)
	}
	return nil
}

func (t *accountTx) session(hash string) (session, error) {
	var session session
	err := t.row(`
		SELECT email, kind, proof, tries, challenge, deadline, expires
		FROM sessions WHERE hash = ? AND expires > ?
	`, hash, t.now.UnixMilli()).Scan(&session.email, &session.kind, &session.proof, &session.tries,
		&session.challenge, &session.deadline, &session.expires)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return session, err
}

func (t *accountTx) issue(hash, email, kind string, lifetime time.Duration, proof string) error {
	return t.exec(`INSERT INTO sessions(hash, email, kind, expires, proof) VALUES (?, ?, ?, ?, ?)`,
		hash, email, kind, t.now.Add(lifetime).UnixMilli(), proof)
}

func (t *accountTx) revoke(email string) error {
	if err := t.exec(`DELETE FROM sessions WHERE email = ?`, email); err != nil {
		return err
	}
	return t.exec(`DELETE FROM devices WHERE email = ?`, email)
}

func (t *accountTx) native(r *http.Request, ip string) (reply, error) {
	if r.URL.Path == "/device/start" {
		return t.startDevice(ip)
	}
	secret := clientBearer(r)
	if secret == "" {
		return reply{}, rejection(401)
	}
	hash := digest(secret)
	if r.URL.Path == "/device/poll" {
		return t.pollDevice(ip, hash)
	}
	session, err := t.session(hash)
	if err != nil {
		return reply{}, err
	}
	if session.kind != "app" {
		return reply{}, rejection(401)
	}
	if r.URL.Path == "/session" {
		if err := t.exec(`DELETE FROM sessions WHERE hash = ?`, hash); err != nil {
			return reply{}, err
		}
	}
	return reply{status: 204}, nil
}

func (t *accountTx) startDevice(ip string) (reply, error) {
	if err := t.limit("start:"+ip, 30, deviceLifetime); err != nil {
		return reply{}, err
	}
	secret := token()
	for range 5 {
		var code [8]byte
		rand.Read(code[:])
		for i, value := range code {
			code[i] = deviceAlphabet[int(value)%len(deviceAlphabet)]
		}
		inserted, err := t.changed(`
			INSERT INTO devices(hash, code, expires) VALUES (?, ?, ?) ON CONFLICT(code) DO NOTHING
		`, digest(secret), string(code[:]), t.now.Add(deviceLifetime).UnixMilli())
		if err != nil {
			return reply{}, err
		}
		if inserted {
			return reply{text: secret + "\t" + string(code[:])}, nil
		}
	}
	return reply{}, errors.New("device code collision")
}

func (t *accountTx) pollDevice(ip, hash string) (reply, error) {
	if err := t.limit("poll:"+ip, 300, time.Minute); err != nil {
		return reply{}, err
	}
	var address sql.NullString
	err := t.row(`SELECT email FROM devices WHERE hash = ? AND expires > ?`, hash, t.now.UnixMilli()).Scan(&address)
	if errors.Is(err, sql.ErrNoRows) {
		return reply{}, rejection(410)
	}
	if err != nil {
		return reply{}, err
	}
	if !address.Valid {
		return reply{status: 202}, nil
	}
	if err := t.exec(`DELETE FROM devices WHERE hash = ?`, hash); err != nil {
		return reply{}, err
	}
	secret := token()
	return reply{text: secret}, t.issue(digest(secret), address.String, "app", appLifetime, "")
}

func (t *accountTx) prepareEmail(email, ip string) (reply, error) {
	if err := t.limit("mail:"+ip, 12, time.Hour); err != nil {
		return reply{}, err
	}
	if len(email) > 254 || !emailPattern.MatchString(email) ||
		strings.Contains(email, "..") || strings.HasPrefix(email, ".") || strings.Contains(email, ".@") {
		return reply{}, rejection(400)
	}
	address := strings.ToLower(email)
	if err := t.limit("pause:"+address, 1, time.Minute); err != nil {
		return reply{}, err
	}
	if err := t.limit("address:"+address, 5, time.Hour); err != nil {
		return reply{}, err
	}
	if err := t.limit("outbound", 200, time.Hour); err != nil {
		return reply{}, err
	}
	number, err := rand.Int(rand.Reader, big.NewInt(100000000))
	if err != nil {
		return reply{}, err
	}
	secret := token()
	code := fmt.Sprintf("%08d", number.Int64())
	if err := t.issue(digest(secret), address, "otp", otpLifetime, digest(secret+code)); err != nil {
		return reply{}, err
	}
	return reply{
		json: accountState{Kind: "otp"}, secret: secret, lifetime: otpLifetime,
		email: address, code: code,
	}, nil
}

func (t *accountTx) verifyCode(secret, hash, code, ip string) (reply, error) {
	if err := t.limit("verify:"+ip, 40, time.Hour); err != nil {
		return reply{}, err
	}
	if !otpPattern.MatchString(code) {
		return reply{}, rejection(400)
	}
	otp, err := t.session(hash)
	if err != nil {
		return reply{}, err
	}
	if otp.kind != "otp" {
		return reply{}, rejection(401)
	}
	if err := t.limit("attempt:"+otp.email, 20, time.Hour); err != nil {
		return reply{}, err
	}
	if subtle.ConstantTimeCompare([]byte(otp.proof), []byte(digest(secret+code))) != 1 {
		query := `UPDATE sessions SET tries = tries + 1 WHERE hash = ?`
		if otp.tries >= 4 {
			query = `DELETE FROM sessions WHERE hash = ?`
		}
		if err := t.exec(query, hash); err != nil {
			return reply{}, err
		}
		return reply{}, rejection(401)
	}
	if err := t.exec(`DELETE FROM sessions WHERE hash = ?`, hash); err != nil {
		return reply{}, err
	}
	if err := t.exec(`INSERT INTO accounts VALUES (?, ?) ON CONFLICT(email) DO NOTHING`, otp.email, token()); err != nil {
		return reply{}, err
	}
	count, err := t.keyCount(otp.email)
	if err != nil {
		return reply{}, err
	}
	kind, lifetime := "web", webLifetime
	if count > 0 {
		kind, lifetime = "mfa", mfaLifetime
	}
	next := token()
	return signedIn(kind, otp.email, next, 0, lifetime), t.issue(digest(next), otp.email, kind, lifetime, "")
}

func (t *accountTx) keyCount(email string) (int, error) {
	var count int
	err := t.row(`SELECT COUNT(*) FROM keys WHERE email = ?`, email).Scan(&count)
	return count, err
}

func (t *accountTx) browser(r *http.Request, ip string, data map[string]json.RawMessage) (reply, error) {
	path := r.URL.Path
	if path == "/email" {
		return t.prepareEmail(stringValue(data, "email"), ip)
	}
	secret := clientCookie(r)
	hash := digest(secret)
	if path == "/verify" {
		return t.verifyCode(secret, hash, stringValue(data, "code"), ip)
	}
	if path == "/logout" {
		return signedOut(), t.exec(`DELETE FROM sessions WHERE hash = ?`, hash)
	}
	session, err := t.session(hash)
	if err != nil {
		return reply{}, err
	}
	if path == "/account" {
		switch session.kind {
		case "web":
			count, err := t.keyCount(session.email)
			return reply{json: accountState{Kind: "web", Email: session.email, Keys: &count}}, err
		case "":
			return reply{json: accountState{Kind: "guest"}}, nil
		default:
			return reply{json: accountState{Kind: session.kind}}, nil
		}
	}
	if session.kind != "web" && session.kind != "mfa" {
		return reply{}, rejection(401)
	}
	if path == "/options" || path == "/passkey" {
		if err := t.limit("passkey:"+ip, 60, 10*time.Minute); err != nil {
			return reply{}, err
		}
		if err := t.limit("key:"+session.email, 30, 10*time.Minute); err != nil {
			return reply{}, err
		}
		if path == "/options" {
			return t.passkeyOptions(hash, session)
		}
		return t.finishPasskey(hash, session, data["response"])
	}
	if session.kind != "web" {
		return reply{}, rejection(401)
	}
	if path == "/revoke" {
		return signedOut(), t.revoke(session.email)
	}
	return t.approveDevice(session.email, ip, stringValue(data, "code"))
}

func (t *accountTx) approveDevice(email, ip, code string) (reply, error) {
	if err := t.limit("approve:"+ip, 30, deviceLifetime); err != nil {
		return reply{}, err
	}
	if err := t.limit("pair:"+email, 10, deviceLifetime); err != nil {
		return reply{}, err
	}
	if !deviceCodePattern.MatchString(code) {
		return reply{}, rejection(400)
	}
	updated, err := t.changed(`UPDATE devices SET email = ? WHERE code = ? AND email IS NULL AND expires > ?`,
		email, code, t.now.UnixMilli())
	if err != nil {
		return reply{}, err
	}
	if !updated {
		return reply{}, rejection(410)
	}
	return reply{json: struct {
		Approved bool `json:"approved"`
	}{true}}, nil
}
