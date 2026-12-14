# Ivoire Songbook

Browse the public index. Link Ivoire to a verified account to download charts.
The account is independent of the piano licence.

## Build and run

Use Go 1.26 or later. Run these commands from `registry/`.

```sh
CGO_ENABLED=0 go test -gcflags='all=-N -l' ./...
CGO_ENABLED=0 go build -o ivoire-registry .
./ivoire-registry
```

The binary includes the account page and its JavaScript. Keep the catalogue and database on disk.
SQLite uses a Go driver and needs no C library.

| Variable | Default | Purpose |
| --- | --- | --- |
| `IVOIRE_LISTEN` | `127.0.0.1:8744` | Address and port for the HTTP listener |
| `IVOIRE_DATA` | `data` | Read-only catalogue directory |
| `IVOIRE_DB` | `songbook.db` | Writable SQLite database outside the catalogue |
| `IVOIRE_ORIGIN` | `https://songbook.froment.software` | Exact public origin, without a trailing slash |
| `IVOIRE_TRUSTED_PROXY` | Unset | Exact loopback IP or the Nomad bridge gateway `172.18.0.1` |
| `CLOUDFLARE_ACCOUNT_ID` | Unset | Cloudflare account with Email Sending enabled |
| `IVOIRE_EMAIL_TOKEN_FILE` | Unset | Path to a file containing a scoped Cloudflare Email Sending API token |

Relative paths start at the process working directory. Create the database parent directory
before starting the service. Give the service user write access to that directory. Back up
the SQLite database with the service stopped or with a SQLite backup tool.

Enable sending from `license@mail.froment.software` to external recipients in Cloudflare.
Keep the token file outside the catalogue. Give only the service user read access.
If either mail setting is missing, public browsing still works. Email requests return 503.

## Deploy the registry

The Songbook workflow calls the shared application CI on changes to the registry,
flake or deployment files on `main`. It also accepts a manual run. It builds
`nix build .#dockerImage`, publishes and signs `ghcr.io/sachahjkl/ivoire-songbook`,
then deploys that digest to the `production` namespace on Nomad.
To redeploy an earlier version, revert the relevant changes on `main`.

Before the first deployment, create the host volume from the application contract.
Mount it at `/var/lib/ivoire`. Put the catalogue under `data/` and the database
under `state/`. Only UID 10001 needs write access to `state/`. Keep the volume
root and catalogue owned by root and readable by the service.

Set `email_token` in the Nomad variable `nomad/jobs/ivoire-songbook` in production.
Read its value from SOPS over stdin. Nomad renders the token into the allocation's
secrets directory and restarts the task when it changes.
`GET /health` checks the index, token file and database. It does not send mail.

## Connect the proxy

Terminate HTTPS at the reverse proxy. Forward the public `Host` to Ivoire.
For a standalone process, keep the listener on loopback. Do not serve the catalogue directly from the proxy.
Keep caching disabled for the service.

If the proxy supplies the client IP, set `IVOIRE_TRUSTED_PROXY` to its exact address.
Replace `X-Real-IP` with one verified client IP. Do not forward the client-supplied value.
For Caddy, set `header_up X-Real-IP {remote_host}` in the `reverse_proxy` block if Caddy receives connections directly.
If another proxy precedes Caddy, configure Caddy to validate forwarding from that proxy first.
Ivoire ignores other forwarding headers. If the peer or header does not match the policy, Ivoire uses the direct peer.
Use a proxy on a host that does not let untrusted local processes connect to the listener.

The origin hostname is the WebAuthn relying party ID. Keep the origin stable.
If you test the page on localhost, set `IVOIRE_ORIGIN=http://localhost:8744` and use `localhost` in the browser.

## Publish the catalogue

Supply these files in `IVOIRE_DATA`:

- `index.tsv`: UTF-8, no header. Separate the lowercase SHA-256, title, composer and playlist with tabs.
- `charts/<sha256>.ireal`: the exact bytes of one decoded iReal record. Hash the bytes without adding a newline.

Publish only records cleared for redistribution. Check each digest.
Publish chart files before replacing the index. Keep private collections out of this directory.
There is no upload endpoint.

## App contract

Use `https://songbook.froment.software`. Send native requests without cookies, an `Origin` header or a request body.
Send bearer credentials only to this origin. Never follow a redirect with credentials.

1. `GET /index.tsv` returns the public index.
2. `POST /device/start` returns `device_secret<TAB>user_code` as plain text with no newline.
   The secret has 64 lowercase hex characters. The code has eight uppercase ASCII letters or digits.
3. Show the code. Open `/activate?code=CODE` in the system browser. The reader compares the code and approves the device.
4. Every three seconds, send `POST /device/poll` with `Authorization: Bearer <device_secret>`.
   Status 202 means pending. Status 200 returns the 64-character app token once.
   Status 410 means expired, unknown or consumed. If the response is lost, start again.
5. `GET /charts/<sha256>.ireal` requires `Authorization: Bearer <token>`. Check the digest before parsing.
6. `DELETE /session` with the same header revokes this app session and returns 204. Delete the local token.

A missing or invalid app credential returns 401. A browser cookie cannot authorize a download.
**End this session** signs out that browser.
**Sign out all devices** revokes all browser and app sessions, including approved devices that have not collected a token.

## Account policy

SQLite persists account handles, passkey records, session hashes and rate limits.
Transactions consume email codes and device grants once, including during concurrent requests.
The email proof depends on the random browser cookie. The browser sends the cookie with same-origin JSON requests.
Every authorization checks expiry. Startup and hourly cleanup remove expired records.

| Control | Limit |
| --- | --- |
| Email delivery | 1 per minute and 5 per hour per address; 12 requests per hour per IP; 200 sends per hour overall |
| Email proof | 10 minutes, 5 attempts per code; 20 attempts per address and 40 per IP per hour |
| Passkey | 5 minutes after email verification; 2 minutes per challenge; 30 requests per address and 60 per IP per 10 minutes |
| Device | 10 minutes; 30 starts per IP per 10 minutes; 300 polls per IP per minute |
| Device approval | 10 per account and 30 per IP per 10 minutes |
| Browser session | 1 hour |
| App session | 30 days |

A reader can register up to five passkeys. Each registration revokes other sessions and outstanding approvals.
After the first registration, every new login requires both email and a passkey with user verification.
Register a backup key before losing the first one. There is no email-only reset.

## Verify the service

The Go tests use temporary SQLite databases, captured email codes and signed ES256 responses.
They need no Cloudflare access or catalogue files.

For a live check, request `/index.tsv` and expect 200. Request a published chart without a token and expect 401.
Verify receipt of an email at an external address. Link the app and check the downloaded digest.
Revoke the session and confirm that the same token returns 401.
Exclude cookies, authorization headers, message bodies and activation URLs from proxy logs.
