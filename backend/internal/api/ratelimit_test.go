package api

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Vidal322/activity-library/internal/config"
	"github.com/Vidal322/activity-library/internal/mail"
	"github.com/Vidal322/activity-library/internal/testutil"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func newLimitedServer(t *testing.T, mutate func(*config.Config)) (http.Handler, *pgxpool.Pool, *fakeClock, *syncBuffer) {
	t.Helper()

	pool := testutil.RequirePool(t)
	testutil.Truncate(t, pool)

	cfg := testConfig()
	mutate(&cfg)

	clock := &fakeClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	buf := &syncBuffer{}
	s := newServer(cfg, pool, mail.NewRecorder(false), clock.Now)
	s.logger = slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	return s.routes(), pool, clock, buf
}

func serveFrom(t *testing.T, h http.Handler, remoteIP, method, path, body string, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = remoteIP + ":40000"
	for k, v := range header {
		req.Header.Set(k, v)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

func loginFrom(t *testing.T, h http.Handler, ip, email, password string) *httptest.ResponseRecorder {
	t.Helper()

	return serveFrom(t, h, ip, http.MethodPost, "/v1/auth/login", loginBody(email, password), nil)
}

func assertStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()

	if rec.Code != want {
		t.Errorf("status = %d, want %d (body %s)", rec.Code, want, rec.Body.String())
	}
}

func assertRateLimited(t *testing.T, rec *httptest.ResponseRecorder, retryAfter string) {
	t.Helper()

	assertStatus(t, rec, http.StatusTooManyRequests)
	if got := rec.Header().Get("Retry-After"); got != retryAfter {
		t.Errorf("Retry-After = %q, want %q", got, retryAfter)
	}
	assertErrorMessage(t, rec.Body.Bytes(), msgTooManyRequests)
}

func assertNotRateLimited(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()

	if rec.Code == http.StatusTooManyRequests {
		t.Errorf("status = 429, want anything else (body %s)", rec.Body.String())
	}
}

func TestLoginPerIPLimitRefusesTheNextAttempt(t *testing.T) {
	h, _, _, _ := newLimitedServer(t, func(c *config.Config) { c.LoginRate.PerIP = 3 })

	for i := 0; i < 3; i++ {
		assertStatus(t, loginFrom(t, h, "192.0.2.1", "nobody@example.com", testPassword), http.StatusUnauthorized)
	}

	assertRateLimited(t, loginFrom(t, h, "192.0.2.1", "nobody@example.com", testPassword), "20")
	assertStatus(t, loginFrom(t, h, "192.0.2.2", "nobody@example.com", testPassword), http.StatusUnauthorized)
}

func TestLoginPerEmailLimitSpansIPs(t *testing.T) {
	h, pool, _, _ := newLimitedServer(t, func(c *config.Config) { c.LoginRate.PerEmail = 3 })
	ctx := testContext(t)
	seedAccount(t, ctx, pool, testEmail, testPassword, true)

	for _, ip := range []string{"192.0.2.1", "192.0.2.2", "192.0.2.3"} {
		assertStatus(t, loginFrom(t, h, ip, testEmail, "wrong-password-1"), http.StatusUnauthorized)
	}

	assertRateLimited(t, loginFrom(t, h, "192.0.2.4", testEmail, "wrong-password-1"), "300")

	rec := loginFrom(t, h, "192.0.2.5", testEmail, testPassword)
	assertRateLimited(t, rec, "300")
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookieName {
			t.Error("a session cookie was set on a rate limited login")
		}
	}
	if n := countSessions(t, ctx, pool); n != 0 {
		t.Errorf("sessions = %d, want 0", n)
	}

	assertStatus(t, loginFrom(t, h, "192.0.2.4", "other@example.com", testPassword), http.StatusUnauthorized)
}

func TestLoginSuccessDoesNotChargeTheEmailBucket(t *testing.T) {
	h, pool, _, _ := newLimitedServer(t, func(c *config.Config) { c.LoginRate.PerEmail = 2 })
	seedAccount(t, testContext(t), pool, testEmail, testPassword, true)

	for i := 0; i < 4; i++ {
		assertStatus(t, loginFrom(t, h, "192.0.2.1", testEmail, testPassword), http.StatusOK)
	}

	assertStatus(t, loginFrom(t, h, "192.0.2.1", testEmail, "wrong-password-1"), http.StatusUnauthorized)
	assertStatus(t, loginFrom(t, h, "192.0.2.1", testEmail, "wrong-password-1"), http.StatusUnauthorized)
	assertRateLimited(t, loginFrom(t, h, "192.0.2.1", testEmail, "wrong-password-1"), "450")
}

func TestLoginFailuresAreIndistinguishableUntilTheLimit(t *testing.T) {
	h, pool, _, _ := newLimitedServer(t, func(c *config.Config) { c.LoginRate.PerEmail = 2 })
	ctx := testContext(t)
	seedAccount(t, ctx, pool, "active@example.com", testPassword, true)
	seedAccount(t, ctx, pool, "inactive@example.com", testPassword, false)

	attempt := func(n int) []*httptest.ResponseRecorder {
		ip := func(i int) string { return "192.0.2." + string(rune('0'+n*3+i)) }
		return []*httptest.ResponseRecorder{
			loginFrom(t, h, ip(1), "active@example.com", "wrong-password-1"),
			loginFrom(t, h, ip(2), "inactive@example.com", testPassword),
			loginFrom(t, h, ip(3), "unknown@example.com", testPassword),
		}
	}

	for n := 0; n < 2; n++ {
		recs := attempt(n)
		for _, rec := range recs {
			assertStatus(t, rec, http.StatusUnauthorized)
			if rec.Body.String() != recs[0].Body.String() {
				t.Errorf("body %q differs from %q", rec.Body.String(), recs[0].Body.String())
			}
		}
	}

	recs := attempt(2)
	for _, rec := range recs {
		assertRateLimited(t, rec, recs[0].Header().Get("Retry-After"))
		if rec.Body.String() != recs[0].Body.String() {
			t.Errorf("body %q differs from %q", rec.Body.String(), recs[0].Body.String())
		}
	}
}

func TestLoginEmailBucketIgnoresCaseAndSpaces(t *testing.T) {
	h, pool, _, _ := newLimitedServer(t, func(c *config.Config) { c.LoginRate.PerEmail = 2 })
	seedAccount(t, testContext(t), pool, testEmail, testPassword, true)

	assertStatus(t, loginFrom(t, h, "192.0.2.1", "  PEDRO@example.com ", "wrong-password-1"), http.StatusUnauthorized)
	assertStatus(t, loginFrom(t, h, "192.0.2.1", "pedro@example.com", "wrong-password-1"), http.StatusUnauthorized)
	assertRateLimited(t, loginFrom(t, h, "192.0.2.1", "Pedro@Example.com", "wrong-password-1"), "450")
}

func TestLoginValidationErrorsDoNotChargeTheEmailBucket(t *testing.T) {
	h, pool, _, _ := newLimitedServer(t, func(c *config.Config) { c.LoginRate.PerEmail = 1 })
	seedAccount(t, testContext(t), pool, testEmail, testPassword, true)

	assertStatus(t, loginFrom(t, h, "192.0.2.1", testEmail, ""), http.StatusUnprocessableEntity)
	assertStatus(t, loginFrom(t, h, "192.0.2.1", testEmail, ""), http.StatusUnprocessableEntity)
	assertStatus(t, loginFrom(t, h, "192.0.2.1", testEmail, "wrong-password-1"), http.StatusUnauthorized)
}

func TestLoginBucketsRefillAfterTheWindow(t *testing.T) {
	h, _, clock, _ := newLimitedServer(t, func(c *config.Config) {
		c.LoginRate.PerIP = 2
		c.LoginRate.PerEmail = 2
	})

	for i := 0; i < 2; i++ {
		assertStatus(t, loginFrom(t, h, "192.0.2.1", "ip-phase-a@example.com", testPassword), http.StatusUnauthorized)
	}
	assertRateLimited(t, loginFrom(t, h, "192.0.2.1", "ip-phase-b@example.com", testPassword), "30")

	clock.Advance(time.Minute)
	assertStatus(t, loginFrom(t, h, "192.0.2.1", "ip-phase-c@example.com", testPassword), http.StatusUnauthorized)

	for _, ip := range []string{"198.51.100.1", "198.51.100.2"} {
		assertStatus(t, loginFrom(t, h, ip, "email-phase@example.com", testPassword), http.StatusUnauthorized)
	}
	assertRateLimited(t, loginFrom(t, h, "198.51.100.3", "email-phase@example.com", testPassword), "450")

	clock.Advance(5 * time.Minute)
	assertRateLimited(t, loginFrom(t, h, "198.51.100.4", "email-phase@example.com", testPassword), "150")

	clock.Advance(10 * time.Minute)
	assertStatus(t, loginFrom(t, h, "198.51.100.5", "email-phase@example.com", testPassword), http.StatusUnauthorized)
}

func TestSignupIsLimitedPerIP(t *testing.T) {
	assertPathIsLimitedPerIP(t, "/v1/users")
}

func TestInvitationLookupIsLimitedPerIP(t *testing.T) {
	assertPathIsLimitedPerIP(t, "/v1/invitations/lookup")
}

func TestInvitationAcceptIsLimitedPerIP(t *testing.T) {
	assertPathIsLimitedPerIP(t, "/v1/invitations/accept")
}

func assertPathIsLimitedPerIP(t *testing.T, path string) {
	t.Helper()

	h, _, _, _ := newLimitedServer(t, func(c *config.Config) { c.LoginRate.PerIP = 2 })

	for i := 0; i < 2; i++ {
		assertNotRateLimited(t, serveFrom(t, h, "192.0.2.1", http.MethodPost, path, `{}`, nil))
	}
	assertRateLimited(t, serveFrom(t, h, "192.0.2.1", http.MethodPost, path, `{}`, nil), "30")
	assertNotRateLimited(t, serveFrom(t, h, "192.0.2.2", http.MethodPost, path, `{}`, nil))
}

func TestInvitationRoutesShareOneBucket(t *testing.T) {
	h, _, _, _ := newLimitedServer(t, func(c *config.Config) { c.LoginRate.PerIP = 2 })

	assertNotRateLimited(t, serveFrom(t, h, "192.0.2.1", http.MethodPost, "/v1/invitations/lookup", `{}`, nil))
	assertNotRateLimited(t, serveFrom(t, h, "192.0.2.1", http.MethodPost, "/v1/invitations/accept", `{}`, nil))
	assertRateLimited(t, serveFrom(t, h, "192.0.2.1", http.MethodPost, "/v1/invitations/lookup", `{}`, nil), "30")
}

func TestRouteGroupsHaveSeparateBuckets(t *testing.T) {
	h, _, _, _ := newLimitedServer(t, func(c *config.Config) { c.LoginRate.PerIP = 1 })

	assertStatus(t, loginFrom(t, h, "192.0.2.1", "nobody@example.com", testPassword), http.StatusUnauthorized)
	assertRateLimited(t, loginFrom(t, h, "192.0.2.1", "nobody@example.com", testPassword), "60")
	assertNotRateLimited(t, serveFrom(t, h, "192.0.2.1", http.MethodPost, "/v1/users", `{}`, nil))
}

func TestForwardedForIsIgnoredByDefault(t *testing.T) {
	h, _, _, _ := newLimitedServer(t, func(c *config.Config) { c.LoginRate.PerIP = 1 })

	login := func(xff string) *httptest.ResponseRecorder {
		return serveFrom(t, h, "192.0.2.1", http.MethodPost, "/v1/auth/login",
			loginBody("nobody@example.com", testPassword), map[string]string{"X-Forwarded-For": xff})
	}

	assertStatus(t, login("198.51.100.1"), http.StatusUnauthorized)
	assertRateLimited(t, login("198.51.100.2"), "60")
}

func TestForwardedForIsUsedWhenTrusted(t *testing.T) {
	h, _, _, _ := newLimitedServer(t, func(c *config.Config) {
		c.LoginRate.PerIP = 1
		c.TrustProxyHeaders = true
	})

	login := func(header map[string]string) *httptest.ResponseRecorder {
		return serveFrom(t, h, "192.0.2.1", http.MethodPost, "/v1/auth/login",
			loginBody("nobody@example.com", testPassword), header)
	}
	xff := func(v string) map[string]string { return map[string]string{"X-Forwarded-For": v} }

	assertStatus(t, login(xff("198.51.100.1")), http.StatusUnauthorized)
	assertStatus(t, login(xff("198.51.100.2")), http.StatusUnauthorized)
	assertRateLimited(t, login(xff("203.0.113.9, 198.51.100.1")), "60")
	assertStatus(t, login(xff("198.51.100.3")), http.StatusUnauthorized)

	assertStatus(t, login(nil), http.StatusUnauthorized)
	assertRateLimited(t, login(nil), "60")
}

func TestRateLimitedLoginIsLoggedWithoutCredentials(t *testing.T) {
	h, _, _, buf := newLimitedServer(t, func(c *config.Config) { c.LoginRate.PerEmail = 1 })

	assertStatus(t, loginFrom(t, h, "192.0.2.1", testEmail, unloggablePassword), http.StatusUnauthorized)
	assertStatus(t, loginFrom(t, h, "192.0.2.1", testEmail, unloggablePassword), http.StatusTooManyRequests)

	line := findLine(t, logLines(t, buf), "Rate limited")
	if line["level"] != "WARN" {
		t.Errorf("level = %v, want WARN", line["level"])
	}
	if line["limit"] != "email" {
		t.Errorf("limit = %v, want email", line["limit"])
	}
	if line["email"] != "p***@example.com" {
		t.Errorf("email = %v, want p***@example.com", line["email"])
	}
	if id, _ := line["request_id"].(string); id == "" {
		t.Error("request_id is empty")
	}

	out := buf.String()
	if strings.Contains(out, testEmail) {
		t.Errorf("the log contains the full email:\n%s", out)
	}
	if strings.Contains(out, unloggablePassword) {
		t.Errorf("the log contains the password:\n%s", out)
	}
}

func TestRateLimitedIPIsLogged(t *testing.T) {
	h, _, _, buf := newLimitedServer(t, func(c *config.Config) { c.LoginRate.PerIP = 1 })

	assertStatus(t, loginFrom(t, h, "192.0.2.1", testEmail, testPassword), http.StatusUnauthorized)
	assertStatus(t, loginFrom(t, h, "192.0.2.1", testEmail, testPassword), http.StatusTooManyRequests)

	line := findLine(t, logLines(t, buf), "Rate limited")
	if line["level"] != "WARN" {
		t.Errorf("level = %v, want WARN", line["level"])
	}
	if line["limit"] != "ip" {
		t.Errorf("limit = %v, want ip", line["limit"])
	}
	if line["ip"] != "192.0.2.1" {
		t.Errorf("ip = %v, want 192.0.2.1", line["ip"])
	}
}

func TestRetryAfterSeconds(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want string
	}{
		{0, "1"},
		{300 * time.Millisecond, "1"},
		{time.Second, "1"},
		{1200 * time.Millisecond, "2"},
		{20 * time.Second, "20"},
		{15 * time.Minute, "900"},
	}

	for _, c := range cases {
		if got := retryAfterSeconds(c.in); got != c.want {
			t.Errorf("retryAfterSeconds(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestMaskEmail(t *testing.T) {
	cases := map[string]string{
		"pedro@example.com": "p***@example.com",
		"a@b.c":             "a***@b.c",
		"@x.com":            "***",
		"noat":              "***",
	}

	for in, want := range cases {
		if got := maskEmail(in); got != want {
			t.Errorf("maskEmail(%q) = %q, want %q", in, got, want)
		}
	}
}
