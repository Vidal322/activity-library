package api

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func corsDo(t *testing.T, method, url, origin string, header map[string]string, cookie *http.Cookie, body string) (*http.Response, []byte) {
	t.Helper()

	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("could not build the %s request: %v", method, err)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, url, err)
	}
	defer res.Body.Close()

	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("could not read the response body: %v", err)
	}

	return res, data
}

func varyIncludes(res *http.Response, token string) bool {
	for _, line := range res.Header.Values("Vary") {
		for _, part := range strings.Split(line, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}

	return false
}

func preflight(t *testing.T, baseURL, path, origin, method string) *http.Response {
	t.Helper()

	res, _ := corsDo(t, http.MethodOptions, baseURL+path, origin, map[string]string{
		"Access-Control-Request-Method":  method,
		"Access-Control-Request-Headers": "content-type",
	}, nil, "")

	return res
}

func assertNoCORSHeaders(t *testing.T, res *http.Response) {
	t.Helper()

	for _, name := range []string{
		"Access-Control-Allow-Origin",
		"Access-Control-Allow-Credentials",
		"Access-Control-Allow-Methods",
		"Access-Control-Max-Age",
	} {
		if got := res.Header.Get(name); got != "" {
			t.Errorf("%s = %q, want empty", name, got)
		}
	}
}

func TestCORSPreflightFromDevOriginSucceeds(t *testing.T) {
	srv, _ := newTestServer(t)

	res := preflight(t, srv.URL, "/v1/auth/login", testAllowedOrigin, http.MethodPost)

	if res.StatusCode != http.StatusNoContent {
		t.Errorf("status = %d, want %d", res.StatusCode, http.StatusNoContent)
	}
	if got := res.Header.Get("Access-Control-Allow-Origin"); got != testAllowedOrigin {
		t.Errorf("Allow-Origin = %q, want %q", got, testAllowedOrigin)
	}
	if got := res.Header.Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("Allow-Credentials = %q, want true", got)
	}
	if got := res.Header.Get("Access-Control-Allow-Methods"); !strings.Contains(got, "POST") {
		t.Errorf("Allow-Methods = %q, want it to contain POST", got)
	}
	if got := res.Header.Get("Access-Control-Allow-Headers"); !strings.Contains(strings.ToLower(got), "content-type") {
		t.Errorf("Allow-Headers = %q, want it to contain Content-Type", got)
	}
	if got := res.Header.Get("Access-Control-Max-Age"); got != "7200" {
		t.Errorf("Max-Age = %q, want 7200", got)
	}
	if !varyIncludes(res, "Origin") {
		t.Errorf("Vary = %v, want it to include Origin", res.Header.Values("Vary"))
	}
}

func TestCORSPreflightForAnAuthenticatedRouteNeedsNoCookie(t *testing.T) {
	srv, _ := newTestServer(t)

	res := preflight(t, srv.URL, "/v1/auth/password", testAllowedOrigin, http.MethodPut)

	if res.StatusCode != http.StatusNoContent {
		t.Errorf("status = %d, want %d", res.StatusCode, http.StatusNoContent)
	}
	if got := res.Header.Get("Access-Control-Allow-Origin"); got != testAllowedOrigin {
		t.Errorf("Allow-Origin = %q, want %q", got, testAllowedOrigin)
	}
	if got := res.Header.Get("Access-Control-Allow-Methods"); !strings.Contains(got, "PUT") {
		t.Errorf("Allow-Methods = %q, want it to contain PUT", got)
	}
}

func TestCORSPreflightFromDisallowedOriginGetsNoCORSHeaders(t *testing.T) {
	srv, _ := newTestServer(t)

	for _, origin := range []string{
		"http://evil.test",
		"http://localhost:5173.evil.test",
		"http://localhost:51730",
		"http://localhost:5173/",
		"null",
	} {
		t.Run(origin, func(t *testing.T) {
			res := preflight(t, srv.URL, "/v1/auth/login", origin, http.MethodPost)

			assertNoCORSHeaders(t, res)
			if res.StatusCode == http.StatusNoContent {
				t.Errorf("status = %d, want anything but %d", res.StatusCode, http.StatusNoContent)
			}
			if !varyIncludes(res, "Origin") {
				t.Errorf("Vary = %v, want it to include Origin", res.Header.Values("Vary"))
			}
		})
	}
}

func TestCORSCredentialedRequestFromDevOriginCarriesTheCookie(t *testing.T) {
	srv, pool := newTestServer(t)
	seedAccount(t, testContext(t), pool, testEmail, testPassword, true)

	res, body := corsDo(t, http.MethodPost, srv.URL+"/v1/auth/login", testAllowedOrigin, nil, nil, loginBody(testEmail, testPassword))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, want %d - body %s", res.StatusCode, http.StatusOK, body)
	}
	if got := res.Header.Get("Access-Control-Allow-Origin"); got != testAllowedOrigin {
		t.Errorf("login Allow-Origin = %q, want %q", got, testAllowedOrigin)
	}
	if got := res.Header.Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("login Allow-Credentials = %q, want true", got)
	}
	cookie := sessionCookieFrom(t, res)

	res, body = corsDo(t, http.MethodGet, srv.URL+"/v1/auth/me", testAllowedOrigin, nil, cookie, "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("me status = %d, want %d - body %s", res.StatusCode, http.StatusOK, body)
	}
	if got := res.Header.Get("Access-Control-Allow-Origin"); got != testAllowedOrigin {
		t.Errorf("me Allow-Origin = %q, want %q", got, testAllowedOrigin)
	}
	if got := res.Header.Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("me Allow-Credentials = %q, want true", got)
	}
	if !varyIncludes(res, "Origin") {
		t.Errorf("Vary = %v, want it to include Origin", res.Header.Values("Vary"))
	}
}

func TestCORSHeadersReachErrorResponses(t *testing.T) {
	srv, _ := newTestServer(t)

	res, _ := corsDo(t, http.MethodGet, srv.URL+"/v1/auth/me", testAllowedOrigin, nil, nil, "")

	if res.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", res.StatusCode, http.StatusUnauthorized)
	}
	if got := res.Header.Get("Access-Control-Allow-Origin"); got != testAllowedOrigin {
		t.Errorf("Allow-Origin = %q, want %q", got, testAllowedOrigin)
	}
	if got := res.Header.Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("Allow-Credentials = %q, want true", got)
	}
}

func TestCORSActualRequestFromDisallowedOriginGetsNoCORSHeaders(t *testing.T) {
	srv, pool := newTestServer(t)
	seedAccount(t, testContext(t), pool, testEmail, testPassword, true)

	res, body := corsDo(t, http.MethodPost, srv.URL+"/v1/auth/login", "", nil, nil, loginBody(testEmail, testPassword))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, want %d - body %s", res.StatusCode, http.StatusOK, body)
	}
	cookie := sessionCookieFrom(t, res)

	res, _ = corsDo(t, http.MethodGet, srv.URL+"/v1/auth/me", "http://evil.test", nil, cookie, "")

	if res.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want %d", res.StatusCode, http.StatusOK)
	}
	assertNoCORSHeaders(t, res)
}

func TestCORSRequestWithoutOriginGetsNoCORSHeaders(t *testing.T) {
	srv, _ := newTestServer(t)

	res, _ := corsDo(t, http.MethodGet, srv.URL+"/health", "", nil, nil, "")

	if res.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want %d", res.StatusCode, http.StatusOK)
	}
	assertNoCORSHeaders(t, res)
	if !varyIncludes(res, "Origin") {
		t.Errorf("Vary = %v, want it to include Origin", res.Header.Values("Vary"))
	}
}

func TestCORSUsesConfiguredOrigins(t *testing.T) {
	cfg := testConfig()
	cfg.CORS.AllowedOrigins = []string{"https://app.example.com"}
	srv, _ := newTestServerWithConfig(t, cfg)

	res := preflight(t, srv.URL, "/v1/auth/login", "https://app.example.com", http.MethodPost)
	if res.StatusCode != http.StatusNoContent {
		t.Errorf("status = %d, want %d", res.StatusCode, http.StatusNoContent)
	}
	if got := res.Header.Get("Access-Control-Allow-Origin"); got != "https://app.example.com" {
		t.Errorf("Allow-Origin = %q, want https://app.example.com", got)
	}

	res = preflight(t, srv.URL, "/v1/auth/login", testAllowedOrigin, http.MethodPost)
	if got := res.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("Allow-Origin = %q, want empty", got)
	}
}

func TestCORSExposesRetryAfter(t *testing.T) {
	srv, _ := newTestServer(t)

	res, _ := corsDo(t, http.MethodGet, srv.URL+"/health", testAllowedOrigin, nil, nil, "")

	if got := res.Header.Get("Access-Control-Expose-Headers"); !strings.Contains(got, "Retry-After") {
		t.Errorf("Expose-Headers = %q, want it to contain Retry-After", got)
	}
}
