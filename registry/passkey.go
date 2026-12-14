package main

import (
	"bytes"
	"encoding/json"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

const maxPasskeys = 5

type keyUser struct {
	email string
	id    []byte
	keys  []webauthn.Credential
}

func (u keyUser) WebAuthnID() []byte                         { return u.id }
func (u keyUser) WebAuthnName() string                       { return u.email }
func (u keyUser) WebAuthnDisplayName() string                { return u.email }
func (u keyUser) WebAuthnCredentials() []webauthn.Credential { return u.keys }

func (t *accountTx) keyUser(email string) (keyUser, error) {
	user := keyUser{email: email}
	var handle string
	if err := t.row(`SELECT handle FROM accounts WHERE email = ?`, email).Scan(&handle); err != nil {
		return user, err
	}
	user.id = []byte(handle)
	rows, err := t.tx.QueryContext(t.ctx, `SELECT credential FROM keys WHERE email = ? ORDER BY id`, email)
	if err != nil {
		return user, err
	}
	defer rows.Close()
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return user, err
		}
		var credential webauthn.Credential
		if err := json.Unmarshal(data, &credential); err != nil {
			return user, err
		}
		user.keys = append(user.keys, credential)
	}
	return user, rows.Err()
}

func (t *accountTx) passkeyOptions(hash string, session session) (reply, error) {
	user, err := t.keyUser(session.email)
	if err != nil {
		return reply{}, err
	}
	var options any
	var ceremony *webauthn.SessionData
	if session.kind == "web" {
		if len(user.keys) >= maxPasskeys {
			return reply{}, rejection(409)
		}
		creation, data, err := t.keys.BeginRegistration(user,
			webauthn.WithExclusions(webauthn.Credentials(user.keys).CredentialDescriptors()))
		if err != nil {
			return reply{}, err
		}
		options, ceremony = creation.Response, data
	} else {
		assertion, data, err := t.keys.BeginLogin(user, webauthn.WithUserVerification(protocol.VerificationRequired))
		if err != nil {
			return reply{}, err
		}
		options, ceremony = assertion.Response, data
	}
	challenge, err := json.Marshal(ceremony)
	if err != nil {
		return reply{}, err
	}
	err = t.exec(`UPDATE sessions SET challenge = ?, deadline = ? WHERE hash = ?`,
		challenge, t.now.Add(challengeLifetime).UnixMilli(), hash)
	return reply{json: options}, err
}

func (t *accountTx) finishPasskey(hash string, session session, response json.RawMessage) (reply, error) {
	if len(session.challenge) == 0 || session.deadline <= t.now.UnixMilli() {
		return reply{}, rejection(401)
	}
	if err := t.exec(`UPDATE sessions SET challenge = NULL, deadline = 0 WHERE hash = ?`, hash); err != nil {
		return reply{}, err
	}
	var ceremony webauthn.SessionData
	if err := json.Unmarshal(session.challenge, &ceremony); err != nil {
		return reply{}, err
	}
	user, err := t.keyUser(session.email)
	if err != nil {
		return reply{}, err
	}
	register := session.kind == "web"
	var credential *webauthn.Credential
	if register {
		if len(user.keys) >= maxPasskeys {
			return reply{}, rejection(409)
		}
		parsed, err := protocol.ParseCredentialCreationResponseBody(bytes.NewReader(response))
		if err != nil {
			return reply{}, rejection(401)
		}
		credential, err = t.keys.CreateCredential(user, ceremony, parsed)
		if err != nil {
			return reply{}, rejection(401)
		}
	} else {
		parsed, err := protocol.ParseCredentialRequestResponseBody(bytes.NewReader(response))
		if err != nil {
			return reply{}, rejection(401)
		}
		credential, err = t.keys.ValidateLogin(user, ceremony, parsed)
		if err != nil || credential.Authenticator.CloneWarning {
			return reply{}, rejection(401)
		}
	}
	now := t.registry.now().UnixMilli()
	if session.deadline <= now || session.expires <= now {
		return reply{}, rejection(401)
	}
	stored, err := json.Marshal(credential)
	if err != nil {
		return reply{}, err
	}
	count := len(user.keys)
	if register {
		inserted, err := t.changed(`INSERT INTO keys VALUES (?, ?, ?) ON CONFLICT(id) DO NOTHING`,
			credential.ID, session.email, stored)
		if err != nil {
			return reply{}, err
		}
		if !inserted {
			return reply{}, rejection(409)
		}
		// Existing sessions and device grants predate the new MFA policy.
		if err := t.revoke(session.email); err != nil {
			return reply{}, err
		}
		count++
	} else {
		if err := t.exec(`UPDATE keys SET credential = ? WHERE id = ?`, stored, credential.ID); err != nil {
			return reply{}, err
		}
		if err := t.exec(`DELETE FROM sessions WHERE hash = ?`, hash); err != nil {
			return reply{}, err
		}
	}
	next := token()
	return signedIn("web", session.email, next, count, webLifetime),
		t.issue(digest(next), session.email, "web", webLifetime, "")
}
