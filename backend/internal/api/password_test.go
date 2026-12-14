package api

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

const newTestPassword = "a-brand-new-passphrase"

func changePassword(t *testing.T, baseURL string, cookie *http.Cookie, body string) (*http.Response, []byte) {
	t.Helper()

	req, err := http.NewRequest(http.MethodPut, baseURL+"/v1/auth/password", strings.NewReader(body))
	if err != nil {
		t.Fatalf("could not build the request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT /v1/auth/password: %v", err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("could not read the response body: %v", err)
	}

	return res, raw
}

func passwordBody(current, next string) string {
	return `{"current_password": "` + current + `", "new_password": "` + next + `"}`
}

func TestHandleChangePasswordSignsOutEverySession(t *testing.T) {
	srv, pool := newTestServer(t)
	ctx := testContext(t)

	seedAccount(t, ctx, pool, testEmail, testPassword, true)
	laptop := login(t, srv.URL, testEmail, testPassword)
	phone := login(t, srv.URL, testEmail, testPassword)

	res, raw := changePassword(t, srv.URL, laptop, passwordBody(testPassword, newTestPassword))
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want %d — body %s", res.StatusCode, http.StatusNoContent, raw)
	}

	var cleared *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == sessionCookieName {
			cleared = c
		}
	}
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Errorf("session cookie = %+v, want it cleared", cleared)
	}

	for name, cookie := range map[string]*http.Cookie{"laptop": laptop, "phone": phone} {
		if status := sendWithCookie(t, http.MethodGet, srv.URL+"/v1/auth/me", cookie); status != http.StatusUnauthorized {
			t.Errorf("%s session: status = %d, want %d", name, status, http.StatusUnauthorized)
		}
	}
}

func TestHandleChangePasswordReplacesThePassword(t *testing.T) {
	srv, pool := newTestServer(t)
	ctx := testContext(t)

	seedAccount(t, ctx, pool, testEmail, testPassword, true)
	cookie := login(t, srv.URL, testEmail, testPassword)

	res, raw := changePassword(t, srv.URL, cookie, passwordBody(testPassword, newTestPassword))
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want %d — body %s", res.StatusCode, http.StatusNoContent, raw)
	}

	if res, body := postLogin(t, srv.URL, loginBody(testEmail, testPassword)); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("old password: status = %d, want %d — body %s", res.StatusCode, http.StatusUnauthorized, body)
	}

	login(t, srv.URL, testEmail, newTestPassword)
}

func TestHandleChangePasswordRefusesAWrongCurrentPassword(t *testing.T) {
	srv, pool := newTestServer(t)
	ctx := testContext(t)

	seedAccount(t, ctx, pool, testEmail, testPassword, true)
	cookie := login(t, srv.URL, testEmail, testPassword)

	res, raw := changePassword(t, srv.URL, cookie, passwordBody("not-the-password", newTestPassword))
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want %d — body %s", res.StatusCode, http.StatusForbidden, raw)
	}
	assertErrorMessage(t, raw, msgWrongPassword)

	if status := sendWithCookie(t, http.MethodGet, srv.URL+"/v1/auth/me", cookie); status != http.StatusOK {
		t.Errorf("session after a refused change: status = %d, want %d", status, http.StatusOK)
	}
	login(t, srv.URL, testEmail, testPassword)
}

func TestHandleChangePasswordValidatesTheBody(t *testing.T) {
	srv, pool := newTestServer(t)
	ctx := testContext(t)

	seedAccount(t, ctx, pool, testEmail, testPassword, true)
	cookie := login(t, srv.URL, testEmail, testPassword)

	cases := []struct {
		name string
		body string
		want string
	}{
		{"missing current", passwordBody("", newTestPassword), "current_password and new_password are required"},
		{"missing new", passwordBody(testPassword, ""), "current_password and new_password are required"},
		{"short new", passwordBody(testPassword, "short"), "password must be at least 8 characters"},
	}

	for _, tc := range cases {
		res, raw := changePassword(t, srv.URL, cookie, tc.body)
		if res.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s: status = %d, want %d — body %s", tc.name, res.StatusCode, http.StatusUnprocessableEntity, raw)
			continue
		}
		assertErrorMessage(t, raw, tc.want)
	}

	res, raw := changePassword(t, srv.URL, cookie, `{"current_password": 1}`)
	if res.StatusCode != http.StatusBadRequest {
		t.Errorf("malformed: status = %d, want %d — body %s", res.StatusCode, http.StatusBadRequest, raw)
	}

	login(t, srv.URL, testEmail, testPassword)
}

func TestHandleChangePasswordRequiresASession(t *testing.T) {
	srv, _ := newTestServer(t)

	res, raw := changePassword(t, srv.URL, nil, passwordBody(testPassword, newTestPassword))
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d — body %s", res.StatusCode, http.StatusUnauthorized, raw)
	}
}
