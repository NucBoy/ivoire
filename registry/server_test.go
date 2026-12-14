package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	testOrigin = "https://songbook.froment.software"
	testEmail  = "player@example.org"
	testIndex  = "digest\tTitle\tComposer\tPlaylist\n"
	testChart  = "chart bytes"
	indexPath  = "/index.tsv"
)

var testChartPath = "/charts/" + strings.Repeat("a", 64) + ".ireal"

type testRegistry struct {
	t        *testing.T
	service  *registry
	cfg      config
	now      time.Time
	outbox   map[string]string
	mailFail bool
}

func setup(t *testing.T) *testRegistry {
	t.Helper()
	root := t.TempDir()
	f := &testRegistry{
		t: t,
		cfg: config{
			data: filepath.Join(root, "data"), database: filepath.Join(root, "accounts.db"),
			origin: testOrigin,
		},
		now: time.Now(), outbox: make(map[string]string),
	}
	if err := os.MkdirAll(filepath.Join(f.cfg.data, "charts"), 0700); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{indexPath: testIndex, testChartPath: testChart} {
		if err := os.WriteFile(filepath.Join(f.cfg.data, path), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	f.open()
	t.Cleanup(func() { f.service.db.Close() })
	return f
}

func (f *testRegistry) open() {
	f.t.Helper()
	var err error
	f.service, err = openRegistry(f.cfg, func(_ context.Context, address, code string) error {
		f.outbox[address] = code
		if f.mailFail {
			return errors.New("fake delivery failure")
		}
		return nil
	})
	if err != nil {
		f.t.Fatal(err)
	}
	f.service.now = func() time.Time { return f.now }
}

func (f *testRegistry) request(method, path string, body io.Reader, headers http.Header) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, body)
	r.Host = rpID
	for name, values := range headers {
		r.Header[name] = values
	}
	w := httptest.NewRecorder()
	f.service.ServeHTTP(w, r)
	return w
}

func (f *testRegistry) post(path string, value any, cookie string) *httptest.ResponseRecorder {
	f.t.Helper()
	body := []byte("{}")
	if value != nil {
		var err error
		body, err = json.Marshal(value)
		if err != nil {
			f.t.Fatal(err)
		}
	}
	return f.request(http.MethodPost, path, bytes.NewReader(body), http.Header{
		"Origin": {testOrigin}, "Content-Type": {"application/json"}, "Cookie": {cookie},
	})
}

func (f *testRegistry) native(method, path, token string) *httptest.ResponseRecorder {
	var headers http.Header
	if token != "" {
		headers = http.Header{"Authorization": {"Bearer " + token}}
	}
	return f.request(method, path, nil, headers)
}

func status(t *testing.T, res *httptest.ResponseRecorder, want int) {
	t.Helper()
	if res.Code != want {
		t.Fatalf("status = %d, want %d; body = %q", res.Code, want, res.Body)
	}
	if want >= 400 && res.Body.Len() != 0 {
		t.Fatalf("failure body = %q, want empty", res.Body)
	}
	if want == 401 && res.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatal("401 lacks bearer challenge")
	}
}

func getCookie(t *testing.T, res *httptest.ResponseRecorder, age int) string {
	t.Helper()
	status(t, res, 200)
	cookies := res.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected one session cookie, got %v", cookies)
	}
	c := cookies[0]
	if c.Name != sessionCookie || c.Path != "/" || c.Domain != "" || !c.Secure || !c.HttpOnly ||
		c.SameSite != http.SameSiteStrictMode || c.MaxAge != age {
		t.Fatalf("invalid session cookie: %v", c)
	}
	if age < 0 && c.Value != "" || age > 0 && !cookieToken.MatchString(c.Value) {
		t.Fatal("invalid cookie value")
	}
	return c.Name + "=" + c.Value
}

func (f *testRegistry) start() (string, string) {
	f.t.Helper()
	res := f.native(http.MethodPost, "/device/start", "")
	status(f.t, res, 200)
	secret, code, ok := strings.Cut(res.Body.String(), "\t")
	if !ok || !cookieToken.MatchString(secret) || !deviceCodePattern.MatchString(code) {
		f.t.Fatalf("invalid start response %q", res.Body)
	}
	return secret, code
}

func (f *testRegistry) email(address string) (string, string) {
	f.t.Helper()
	res := f.post("/email", map[string]string{"email": address}, "")
	cookie := getCookie(f.t, res, 600)
	code := f.outbox[strings.ToLower(address)]
	if !otpPattern.MatchString(code) {
		f.t.Fatalf("invalid email code %q", code)
	}
	return cookie, code
}

func (f *testRegistry) login(age int) string {
	f.t.Helper()
	otp, code := f.email(testEmail)
	return getCookie(f.t, f.post("/verify", codeValue(code), otp), age)
}

func codeValue(code string) map[string]string {
	return map[string]string{"code": code}
}

func TestRouteGate(t *testing.T) {
	f := setup(t)
	index := f.native(http.MethodGet, indexPath, "")
	status(t, index, 200)
	if index.Body.String() != testIndex || index.Header().Get("Content-Type") != "text/tab-separated-values; charset=utf-8" {
		t.Fatalf("unexpected index response: %q", index.Body)
	}
	for _, path := range []string{
		"/", "/?lang=fr", "/activate?code=ABCD2345", "/account.js",
	} {
		res := f.native(http.MethodGet, path, "")
		status(t, res, 200)
		for _, header := range []string{"Content-Security-Policy", "Referrer-Policy", "Cross-Origin-Resource-Policy", "X-Content-Type-Options"} {
			if res.Header().Get(header) == "" {
				t.Errorf("%s lacks %s", path, header)
			}
		}
	}
	for _, path := range []string{
		indexPath + "?x", indexPath + "?", "/%69ndex.tsv", "/data/index.tsv", "/charts%2Ftest",
		testChartPath + "?x", testChartPath + "/", strings.ToUpper(testChartPath), "/_headers", "/account.js?x",
		"/charts/../index.tsv", "/charts//" + strings.Repeat("a", 64) + ".ireal",
	} {
		status(t, f.native(http.MethodGet, path, ""), 404)
	}
	status(t, f.native(http.MethodPut, testChartPath, ""), 404)
	status(t, f.native(http.MethodHead, indexPath, ""), 404)
	status(t, f.native(http.MethodGet, testChartPath, ""), 401)
	status(t, f.native(http.MethodPost, "/device/start?x", ""), 404)
	status(t, f.native(http.MethodGet, "/session", ""), 404)

	for _, tc := range []struct {
		path    string
		body    string
		headers http.Header
		want    int
	}{
		{"/device/start", "", http.Header{"Origin": {testOrigin}}, 403},
		{"/device/start", "", http.Header{"Origin": {""}}, 403},
		{"/device/start", "{}", nil, 400},
		{"/account", "{}", nil, 403},
		{"/account", "{}", http.Header{"Origin": {"https://other.example"}, "Content-Type": {"application/json"}}, 403},
		{"/account", "{}", http.Header{"Origin": {testOrigin}, "Content-Type": {"application/json; charset=utf-8"}}, 403},
		{"/account", "{}", http.Header{"Origin": {testOrigin, testOrigin}, "Content-Type": {"application/json"}}, 403},
		{"/account", "{}", http.Header{"Origin": {testOrigin}, "Content-Type": {"application/json", "text/plain"}}, 403},
		{"/account", "[]", http.Header{"Origin": {testOrigin}, "Content-Type": {"application/json"}}, 400},
		{"/account", "null", http.Header{"Origin": {testOrigin}, "Content-Type": {"application/json"}}, 400},
		{"/account", "{}{}", http.Header{"Origin": {testOrigin}, "Content-Type": {"application/json"}}, 400},
		{"/account", strings.Repeat(" ", maxBody+1), http.Header{"Origin": {testOrigin}, "Content-Type": {"application/json"}}, 413},
	} {
		status(t, f.request(http.MethodPost, tc.path, strings.NewReader(tc.body), tc.headers), tc.want)
	}
	r := httptest.NewRequest(http.MethodGet, indexPath, nil)
	r.Host = "other.example"
	r.Header.Set("X-Forwarded-Host", "songbook.froment.software")
	w := httptest.NewRecorder()
	f.service.ServeHTTP(w, r)
	status(t, w, 404)
}

func TestHealthRouteGate(t *testing.T) {
	f := setup(t)
	tokenPath := filepath.Join(t.TempDir(), "email-token")
	t.Setenv("IVOIRE_EMAIL_TOKEN_FILE", tokenPath)
	t.Setenv("CLOUDFLARE_ACCOUNT_ID", "")
	if err := os.WriteFile(tokenPath, []byte("test-token\n"), 0600); err != nil {
		t.Fatal(err)
	}

	const internalHost = "172.18.0.4:8744"
	for _, tc := range []struct {
		method, target, host string
		want                 int
	}{
		{http.MethodGet, "/health", internalHost, 200},
		{http.MethodGet, "/health", rpID, 200},
		{http.MethodGet, "/health?", internalHost, 404},
		{http.MethodGet, "/health?probe=1", rpID, 404},
		{http.MethodGet, "/%68ealth", internalHost, 404},
		{http.MethodGet, "/health/", internalHost, 404},
		{http.MethodGet, "http://" + internalHost + "/health", internalHost, 404},
		{http.MethodHead, "/health", internalHost, 404},
		{http.MethodPost, "/health", rpID, 404},
		{http.MethodGet, "/", internalHost, 404},
		{http.MethodGet, "/index.tsv", internalHost, 404},
		{http.MethodPost, "/device/start", internalHost, 404},
	} {
		t.Run(tc.method+" "+tc.host+" "+tc.target, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.target, nil)
			r.Host = tc.host
			w := httptest.NewRecorder()
			f.service.ServeHTTP(w, r)
			status(t, w, tc.want)
			if w.Body.Len() != 0 || w.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatal("health response has a body or allows caching")
			}
		})
	}
	if len(f.outbox) != 0 {
		t.Fatal("health check sent mail")
	}
}

func TestHealthDependencies(t *testing.T) {
	for _, failure := range []string{
		"missing index", "empty index", "index directory",
		"unset token", "missing token", "empty token", "blank token", "token directory",
		"missing database table", "closed database",
	} {
		t.Run(failure, func(t *testing.T) {
			f := setup(t)
			index := filepath.Join(f.cfg.data, "index.tsv")
			token := filepath.Join(t.TempDir(), "email-token")
			t.Setenv("IVOIRE_EMAIL_TOKEN_FILE", token)
			if err := os.WriteFile(token, []byte("test-token"), 0600); err != nil {
				t.Fatal(err)
			}
			var err error
			switch failure {
			case "missing index":
				err = os.Remove(index)
			case "empty index":
				err = os.Truncate(index, 0)
			case "index directory":
				err = os.Remove(index)
				if err == nil {
					err = os.Mkdir(index, 0700)
				}
			case "unset token":
				t.Setenv("IVOIRE_EMAIL_TOKEN_FILE", "")
			case "missing token":
				err = os.Remove(token)
			case "empty token":
				err = os.Truncate(token, 0)
			case "blank token":
				err = os.WriteFile(token, []byte(" \n\t"), 0600)
			case "token directory":
				t.Setenv("IVOIRE_EMAIL_TOKEN_FILE", filepath.Dir(token))
			case "missing database table":
				_, err = f.service.db.Exec(`DROP TABLE accounts`)
			case "closed database":
				err = f.service.db.Close()
			}
			if err != nil {
				t.Fatal(err)
			}
			status(t, f.native(http.MethodGet, "/health", ""), 503)
		})
	}
}

func TestPairingAndChartAuthorization(t *testing.T) {
	f := setup(t)
	device, code := f.start()
	status(t, f.native(http.MethodPost, "/device/poll", device), 202)
	web := f.login(3600)
	status(t, f.request(http.MethodGet, testChartPath, nil, http.Header{"Cookie": {web}}), 401)
	status(t, f.native(http.MethodGet, testChartPath, strings.TrimPrefix(web, sessionCookie+"=")), 401)
	status(t, f.request(http.MethodPost, "/approve", strings.NewReader(`{"code":"`+code+`"}`),
		http.Header{"Origin": {"https://other.example"}, "Content-Type": {"application/json"}, "Cookie": {web}}), 403)
	status(t, f.native(http.MethodPost, "/device/poll", device), 202)
	status(t, f.post("/approve", codeValue(code), web), 200)
	status(t, f.post("/approve", codeValue(code), web), 410)

	redeemed := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { redeemed <- f.native(http.MethodPost, "/device/poll", device) }()
	}
	results := []*httptest.ResponseRecorder{<-redeemed, <-redeemed}
	slices.SortFunc(results, func(a, b *httptest.ResponseRecorder) int { return a.Code - b.Code })
	status(t, results[0], 200)
	status(t, results[1], 410)
	token := results[0].Body.String()
	if !cookieToken.MatchString(token) {
		t.Fatalf("invalid app token %q", token)
	}

	for _, headers := range []http.Header{
		{"Authorization": {"Bearer " + token}},
		{"Authorization": {"BEARER " + token}, "Range": {"bytes=0-1"}, "If-None-Match": {"*"}},
	} {
		file := f.request(http.MethodGet, testChartPath, nil, headers)
		status(t, file, 200)
		if file.Body.String() != testChart || file.Header().Get("Cache-Control") != "private, no-store" ||
			file.Header().Get("Content-Type") != "application/octet-stream" {
			t.Fatalf("unexpected chart response: %q", file.Body)
		}
	}
	status(t, f.native(http.MethodDelete, "/session", token), 204)
	status(t, f.native(http.MethodGet, testChartPath, token), 401)

	expired, _ := f.start()
	f.now = f.now.Add(11 * time.Minute)
	status(t, f.native(http.MethodPost, "/device/poll", expired), 410)
	device, code = f.start()
	status(t, f.post("/approve", codeValue(code), web), 200)
	token = f.native(http.MethodPost, "/device/poll", device).Body.String()
	f.now = f.now.Add(webLifetime)
	status(t, f.post("/approve", codeValue(code), web), 401)
	status(t, f.native(http.MethodGet, testChartPath, token), 200)
	f.now = f.now.Add(appLifetime)
	status(t, f.native(http.MethodGet, testChartPath, token), 401)
}

func TestEmailVerificationLimits(t *testing.T) {
	f := setup(t)
	otp, code := f.email("Player@example.org")
	status(t, f.post("/email", map[string]string{"email": testEmail}, ""), 429)
	if len(f.outbox) != 1 {
		t.Fatalf("outbox contains %d addresses, want 1", len(f.outbox))
	}
	status(t, f.post("/verify", codeValue(code), ""), 401)
	wrong := "11111111"
	if wrong == code {
		wrong = "22222222"
	}
	for range 5 {
		status(t, f.post("/verify", codeValue(wrong), otp), 401)
	}
	status(t, f.post("/verify", codeValue(code), otp), 401)

	f.now = f.now.Add(2 * time.Minute)
	old, code := f.email(testEmail)
	f.now = f.now.Add(11 * time.Minute)
	status(t, f.post("/verify", codeValue(code), old), 401)
	fresh, code := f.email(testEmail)
	web := getCookie(t, f.post("/verify", codeValue(code), fresh), 3600)
	status(t, f.post("/verify", codeValue(code), fresh), 401)
	getCookie(t, f.post("/logout", nil, web), -1)
	status(t, f.post("/options", nil, web), 401)
	for i := range 8 {
		f.email("player" + string(rune('0'+i)) + "@example.org")
	}
	status(t, f.post("/email", map[string]string{"email": "limited@example.org"}, ""), 429)
}

func TestMailFailureLeavesPublicIndexAndNoOTP(t *testing.T) {
	f := setup(t)
	f.mailFail = true
	res := f.post("/email", map[string]string{"email": testEmail}, "")
	status(t, res, 503)
	if res.Header().Get("Set-Cookie") != "" {
		t.Fatal("failed delivery set a cookie")
	}
	status(t, f.native(http.MethodGet, indexPath, ""), 200)
	var count int
	if err := f.service.db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE kind = 'otp'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed delivery left %d OTP sessions; error = %v", count, err)
	}
	status(t, f.post("/email", map[string]string{"email": testEmail}, ""), 429)
}

func TestProxyIPAndRateLimit(t *testing.T) {
	f := setup(t)
	r := httptest.NewRequest(http.MethodPost, "/device/start", nil)
	r.Host = rpID
	r.RemoteAddr = "127.0.0.1:12345"
	r.Header.Set("X-Real-IP", "192.0.2.1")
	r.Header.Set("X-Forwarded-For", "192.0.2.2")
	r.Header.Set("CF-Connecting-IP", "192.0.2.3")
	if got := f.service.clientIP(r); got != "127.0.0.1" {
		t.Fatal(got)
	}
	f.service.cfg.trustedProxy = netip.MustParseAddr("127.0.0.1")
	if got := f.service.clientIP(r); got != "192.0.2.1" {
		t.Fatal(got)
	}
	r.Header.Add("X-Real-IP", "192.0.2.4")
	if got := f.service.clientIP(r); got != "127.0.0.1" {
		t.Fatal(got)
	}
	r.Header.Set("X-Real-IP", "192.0.2.1, 192.0.2.4")
	if got := f.service.clientIP(r); got != "127.0.0.1" {
		t.Fatal(got)
	}
	r.RemoteAddr = "192.0.2.5:12345"
	for i := range 31 {
		ip := netip.AddrFrom4([4]byte{192, 0, 2, byte(10 + i)})
		r.Header.Set("X-Real-IP", ip.String())
		w := httptest.NewRecorder()
		f.service.ServeHTTP(w, r)
		if i == 30 {
			status(t, w, 429)
		} else {
			status(t, w, 200)
		}
	}
	t.Setenv("IVOIRE_TRUSTED_PROXY", "192.0.2.1")
	if _, err := loadConfig(); err == nil {
		t.Fatal("accepted an untrusted proxy address")
	}
}

func TestTrustedProxyConfig(t *testing.T) {
	for _, tc := range []struct{ value, want string }{
		{"", ""},
		{"127.0.0.1", "127.0.0.1"},
		{"::1", "::1"},
		{"172.18.0.1", "172.18.0.1"},
		{"::ffff:172.18.0.1", "172.18.0.1"},
		{"172.18.0.2", ""},
		{"10.0.0.1", ""},
		{"172.18.0.1/32", ""},
		{"172.18.0.0/16", ""},
		{"8.8.8.8", ""},
		{"0.0.0.0", ""},
		{"::1%lo", ""},
		{"172.18.0.1:12345", ""},
		{"localhost", ""},
	} {
		t.Run(tc.value, func(t *testing.T) {
			t.Setenv("IVOIRE_TRUSTED_PROXY", tc.value)
			cfg, err := loadConfig()
			if tc.value != "" && tc.want == "" {
				if err == nil {
					t.Fatal("accepted an untrusted proxy address")
				}
				return
			}
			var want netip.Addr
			if tc.want != "" {
				want = netip.MustParseAddr(tc.want)
			}
			if err != nil || cfg.trustedProxy != want {
				t.Fatalf("trusted proxy = %v, want %v; error = %v", cfg.trustedProxy, want, err)
			}
		})
	}
}

func TestNomadProxyMatchesOnlyGateway(t *testing.T) {
	t.Setenv("IVOIRE_TRUSTED_PROXY", "172.18.0.1")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	service := registry{cfg: cfg}
	r := httptest.NewRequest(http.MethodGet, indexPath, nil)
	r.Header.Set("X-Real-IP", "192.0.2.1")
	r.RemoteAddr = "172.18.0.1:12345"
	if got := service.clientIP(r); got != "192.0.2.1" {
		t.Fatalf("gateway client IP = %s", got)
	}
	r.RemoteAddr = "172.18.0.2:12345"
	if got := service.clientIP(r); got != "172.18.0.2" {
		t.Fatalf("untrusted peer client IP = %s", got)
	}
}

func TestDurabilityAndCatalogueBoundary(t *testing.T) {
	f := setup(t)
	web := f.login(3600)
	device, code := f.start()
	status(t, f.post("/approve", codeValue(code), web), 200)
	if err := f.service.db.Close(); err != nil {
		t.Fatal(err)
	}
	f.open()
	poll := f.native(http.MethodPost, "/device/poll", device)
	status(t, poll, 200)
	token := poll.Body.String()
	status(t, f.native(http.MethodGet, testChartPath, token), 200)
	status(t, f.post("/email", map[string]string{"email": testEmail}, ""), 429)

	if err := os.Symlink(f.cfg.database, filepath.Join(f.cfg.data, "charts", strings.Repeat("b", 64)+".ireal")); err != nil {
		t.Fatal(err)
	}
	status(t, f.native(http.MethodGet, "/charts/"+strings.Repeat("b", 64)+".ireal", token), 404)
	cfg := f.cfg
	cfg.database = filepath.Join(cfg.data, "accounts.db")
	if service, err := openRegistry(cfg, f.service.mail); err == nil {
		service.db.Close()
		t.Fatal("allowed database inside the public catalogue")
	}
	f.now = f.now.Add(appLifetime + time.Hour)
	if err := f.service.clean(context.Background()); err != nil {
		t.Fatal(err)
	}
	var counts [4]int
	err := f.service.db.QueryRow(`SELECT
		(SELECT COUNT(*) FROM limits),
		(SELECT COUNT(*) FROM sessions),
		(SELECT COUNT(*) FROM devices),
		(SELECT COUNT(*) FROM accounts)
	`).Scan(&counts[0], &counts[1], &counts[2], &counts[3])
	if err != nil || !reflect.DeepEqual(counts, [4]int{0, 0, 0, 1}) {
		t.Fatalf("cleanup counts = %v; error = %v", counts, err)
	}
}
