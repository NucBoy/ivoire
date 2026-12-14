package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
)

const rpID = "songbook.froment.software"

type virtualKey struct {
	key *ecdsa.PrivateKey
	id  []byte
}

func newVirtualKey(t *testing.T) virtualKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 32)
	rand.Read(id)
	return virtualKey{key: key, id: id}
}

type passkeyAttempt struct {
	challenge string
	origin    string
	relying   string
	flags     byte
	counter   uint32
	register  bool
}

func (key virtualKey) response(t *testing.T, attempt passkeyAttempt) map[string]any {
	t.Helper()
	operation := "webauthn.get"
	if attempt.register {
		operation = "webauthn.create"
	}
	if attempt.origin == "" {
		attempt.origin = testOrigin
	}
	if attempt.relying == "" {
		attempt.relying = rpID
	}
	client, err := json.Marshal(map[string]string{
		"type": operation, "origin": attempt.origin, "challenge": attempt.challenge,
	})
	if err != nil {
		t.Fatal(err)
	}
	siteHash := sha256.Sum256([]byte(attempt.relying))
	auth := append(siteHash[:], attempt.flags)
	auth = binary.BigEndian.AppendUint32(auth, attempt.counter)

	base64URL := base64.RawURLEncoding.EncodeToString
	response := map[string]string{"clientDataJSON": base64URL(client)}
	if attempt.register {
		// Encode an ES256 COSE key with the real public coordinates.
		cose, err := cbor.Marshal(map[int]any{
			1: 2, 3: -7, -1: 1,
			-2: key.key.X.FillBytes(make([]byte, 32)),
			-3: key.key.Y.FillBytes(make([]byte, 32)),
		})
		if err != nil {
			t.Fatal(err)
		}
		auth = append(auth, make([]byte, 16)...)
		auth = binary.BigEndian.AppendUint16(auth, uint16(len(key.id)))
		auth = append(auth, key.id...)
		auth = append(auth, cose...)
		attestation, err := cbor.Marshal(map[string]any{
			"fmt": "none", "attStmt": map[string]any{}, "authData": auth,
		})
		if err != nil {
			t.Fatal(err)
		}
		response["attestationObject"] = base64URL(attestation)
	} else {
		clientHash := sha256.Sum256(client)
		proof := sha256.Sum256(append(auth, clientHash[:]...))
		signature, err := ecdsa.SignASN1(rand.Reader, key.key, proof[:])
		if err != nil {
			t.Fatal(err)
		}
		response["authenticatorData"] = base64URL(auth)
		response["signature"] = base64URL(signature)
	}
	return map[string]any{"response": map[string]any{
		"id": base64URL(key.id), "rawId": base64URL(key.id), "type": "public-key",
		"clientExtensionResults": map[string]any{}, "response": response,
	}}
}

type passkeyOptions struct {
	Challenge              string `json:"challenge"`
	RelyingParty           string `json:"rpId"`
	UserVerification       string `json:"userVerification"`
	AuthenticatorSelection struct {
		UserVerification string `json:"userVerification"`
		ResidentKey      string `json:"residentKey"`
	} `json:"authenticatorSelection"`
	Allowed []struct {
		ID string `json:"id"`
	} `json:"allowCredentials"`
}

func (f *testRegistry) options(cookie string) passkeyOptions {
	f.t.Helper()
	res := f.post("/options", nil, cookie)
	status(f.t, res, 200)
	var options passkeyOptions
	if err := json.Unmarshal(res.Body.Bytes(), &options); err != nil || options.Challenge == "" {
		f.t.Fatalf("invalid passkey options %q; error = %v", res.Body, err)
	}
	return options
}

func TestWebAuthnFullFlow(t *testing.T) {
	f := setup(t)
	web := f.login(3600)

	device, code := f.start()
	status(t, f.post("/approve", codeValue(code), web), 200)
	poll := f.native(http.MethodPost, "/device/poll", device)
	status(t, poll, 200)
	oldToken := poll.Body.String()

	oldDevice, code := f.start()
	status(t, f.post("/approve", codeValue(code), web), 200)
	key := newVirtualKey(t)
	options := f.options(web)
	if options.AuthenticatorSelection.UserVerification != "required" || options.AuthenticatorSelection.ResidentKey != "preferred" {
		t.Fatalf("invalid registration policy: %+v", options)
	}
	register := key.response(t, passkeyAttempt{challenge: options.Challenge, flags: 0x45, register: true})
	registered := getCookie(t, f.post("/passkey", register, web), 3600)
	status(t, f.native(http.MethodGet, testChartPath, oldToken), 401)
	status(t, f.native(http.MethodPost, "/device/poll", oldDevice), 410)
	status(t, f.post("/options", nil, web), 401)

	if err := f.service.db.Close(); err != nil {
		t.Fatal(err)
	}
	f.open()
	f.now = f.now.Add(2 * time.Minute)
	pending := f.login(300)
	account := f.post("/account", nil, pending)
	status(t, account, 200)
	if account.Body.String() != `{"kind":"mfa"}` {
		t.Fatalf("pending account exposed state: %q", account.Body)
	}
	device, code = f.start()
	status(t, f.post("/approve", codeValue(code), pending), 401)
	status(t, f.post("/revoke", nil, pending), 401)
	status(t, f.native(http.MethodPost, "/device/poll", device), 202)

	options = f.options(pending)
	if options.RelyingParty != rpID || options.UserVerification != "required" ||
		len(options.Allowed) != 1 || options.Allowed[0].ID != base64.RawURLEncoding.EncodeToString(key.id) {
		t.Fatalf("invalid authentication policy: %+v", options)
	}

	for _, bad := range []passkeyAttempt{
		{origin: "https://other.example", flags: 0x05},
		{relying: "other.example", flags: 0x05},
		{flags: 0x01},
	} {
		bad.challenge = options.Challenge
		bad.counter = 1
		status(t, f.post("/passkey", key.response(t, bad), pending), 401)
		valid := key.response(t, passkeyAttempt{challenge: bad.challenge, counter: 1, flags: 0x05})
		status(t, f.post("/passkey", valid, pending), 401)
		options = f.options(pending)
	}
	expired := key.response(t, passkeyAttempt{challenge: options.Challenge, counter: 1, flags: 0x05})
	f.now = f.now.Add(3 * time.Minute)
	status(t, f.post("/passkey", expired, pending), 401)

	options = f.options(pending)
	assert := key.response(t, passkeyAttempt{challenge: options.Challenge, counter: 1, flags: 0x05})
	verified := getCookie(t, f.post("/passkey", assert, pending), 3600)
	status(t, f.post("/passkey", assert, pending), 401)
	status(t, f.post("/approve", codeValue(code), verified), 200)
	poll = f.native(http.MethodPost, "/device/poll", device)
	status(t, poll, 200)
	token := poll.Body.String()
	status(t, f.native(http.MethodGet, testChartPath, token), 200)

	f.now = f.now.Add(2 * time.Minute)
	pending = f.login(300)
	options = f.options(pending)
	clone := key.response(t, passkeyAttempt{challenge: options.Challenge, counter: 1, flags: 0x05})
	status(t, f.post("/passkey", clone, pending), 401)
	options = f.options(pending)
	assert = key.response(t, passkeyAttempt{challenge: options.Challenge, counter: 2, flags: 0x05})
	getCookie(t, f.post("/passkey", assert, pending), 3600)

	uncollected, freshCode := f.start()
	status(t, f.post("/approve", codeValue(freshCode), verified), 200)
	getCookie(t, f.post("/revoke", nil, registered), -1)
	status(t, f.native(http.MethodGet, testChartPath, token), 401)
	status(t, f.native(http.MethodPost, "/device/poll", uncollected), 410)
	status(t, f.post("/options", nil, verified), 401)
}

func TestPasskeyCapAndDuplicate(t *testing.T) {
	f := setup(t)
	web := f.login(3600)
	first := newVirtualKey(t)
	register := func(cookie string, key virtualKey) *httptest.ResponseRecorder {
		options := f.options(cookie)
		return f.post("/passkey", key.response(t, passkeyAttempt{
			challenge: options.Challenge, flags: 0x45, register: true,
		}), cookie)
	}
	web = getCookie(t, register(web, first), 3600)
	status(t, register(web, first), 409)
	for range maxPasskeys - 1 {
		web = getCookie(t, register(web, newVirtualKey(t)), 3600)
	}
	status(t, f.post("/options", nil, web), 409)
	if count := f.post("/account", nil, web).Body.String(); count != `{"kind":"web","email":"player@example.org","keys":5}` {
		t.Fatalf("invalid account state: %q", count)
	}
}
