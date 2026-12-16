package api

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"
)

func deleteAccount(t *testing.T, baseURL string, cookie *http.Cookie) (*http.Response, []byte) {
	t.Helper()

	req, err := http.NewRequest(http.MethodDelete, baseURL+"/v1/auth/me", nil)
	if err != nil {
		t.Fatalf("could not build the request: %v", err)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("DELETE /v1/auth/me: %v", err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("could not read the response body: %v", err)
	}

	return res, raw
}

func TestHandleDeleteAccountSignsOutAndHidesTheAccount(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)
	ctx := testContext(t)

	memberID := seedAccount(t, ctx, pool, testEmail, testPassword, true)
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, memberID); err != nil {
		t.Fatalf("could not admit the member: %v", err)
	}
	insertGame(t, ctx, pool, testGame{
		ID:              testGamePublishedNewer,
		Title:           "Corrida dos Sacos",
		Description:     "Saltar até à meta.",
		MinParticipants: ptr(int32(4)),
		MaxParticipants: ptr(int32(20)),
		DurationMin:     ptr(int32(10)),
		DurationMax:     ptr(int32(20)),
		NoMaterials:     true,
		PublishState:    "published",
		CreatedAt:       time.Now(),
		Authors:         []string{memberID},
	})
	cookie := login(t, baseURL, testEmail, testPassword)

	res, raw := deleteAccount(t, baseURL, cookie)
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

	loginRes, loginRaw := postLogin(t, baseURL, loginBody(testEmail, testPassword))
	if loginRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("login status = %d, want %d — body %s", loginRes.StatusCode, http.StatusUnauthorized, loginRaw)
	}
	assertErrorMessage(t, loginRaw, msgInvalidCredentials)

	_, members := listMembers(t, baseURL)
	for _, m := range members.Members {
		if m.ID == memberID {
			t.Errorf("the deleted account is still listed as a member")
		}
	}

	status, gameRaw := getGame(t, baseURL, testGamePublishedNewer)
	if status != http.StatusOK {
		t.Fatalf("read game: status = %d, want %d — body %s", status, http.StatusOK, gameRaw)
	}
	var game gameDetail
	if err := json.Unmarshal(gameRaw, &game); err != nil {
		t.Fatalf("could not decode the game %s: %v", gameRaw, err)
	}
	if len(game.Authors) != 1 || game.Authors[0].ID != memberID || game.Authors[0].Name != "Pedro" {
		t.Errorf("authors = %+v, want only Pedro (%s)", game.Authors, memberID)
	}
}

func TestHandleDeleteAccountEndsEveryOtherSession(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)
	ctx := testContext(t)

	memberID := seedAccount(t, ctx, pool, testEmail, testPassword, true)
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, memberID); err != nil {
		t.Fatalf("could not admit the member: %v", err)
	}
	laptop := login(t, baseURL, testEmail, testPassword)
	phone := login(t, baseURL, testEmail, testPassword)

	res, raw := deleteAccount(t, baseURL, laptop)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want %d — body %s", res.StatusCode, http.StatusNoContent, raw)
	}

	for _, path := range []string{"/v1/auth/me", "/v1/games"} {
		if status := sendWithCookie(t, http.MethodGet, baseURL+path, phone); status != http.StatusUnauthorized {
			t.Errorf("GET %s with the other session: status = %d, want %d", path, status, http.StatusUnauthorized)
		}
	}

	var live int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM sessions WHERE user_id = $1 AND revoked_at IS NULL`, memberID,
	).Scan(&live); err != nil {
		t.Fatalf("could not count the sessions: %v", err)
	}
	if live != 0 {
		t.Errorf("%d live sessions remain, want 0", live)
	}
}

func TestHandleDeleteAccountRefusesTheLastAdmin(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	status, raw := send(t, http.MethodDelete, baseURL+"/v1/auth/me", ``, true)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusConflict, raw)
	}
	assertErrorMessage(t, raw, "the organization must keep at least one admin")

	if status, raw := send(t, http.MethodGet, baseURL+"/v1/members", ``, true); status != http.StatusOK {
		t.Errorf("session after refusal: status = %d, want %d — body %s", status, http.StatusOK, raw)
	}
	if role := roleOf(t, baseURL, testSessionUserID); role != "admin" {
		t.Errorf("role = %q, want the admin left in place", role)
	}
}

func TestHandleDeleteAccountLetsAnAdminGoWhileAnotherRemains(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)
	ctx := testContext(t)

	secondID := seedAccount(t, ctx, pool, testEmail, testPassword, true)
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'admin' WHERE id = $1`, secondID); err != nil {
		t.Fatalf("could not promote the second admin: %v", err)
	}
	cookie := login(t, baseURL, testEmail, testPassword)

	res, raw := deleteAccount(t, baseURL, cookie)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want %d — body %s", res.StatusCode, http.StatusNoContent, raw)
	}

	_, members := listMembers(t, baseURL)
	var sawSession bool
	for _, m := range members.Members {
		if m.ID == secondID {
			t.Errorf("the deleted admin is still listed")
		}
		if m.ID == testSessionUserID {
			sawSession = true
		}
	}
	if !sawSession {
		t.Error("the remaining admin is missing from the member list")
	}
}

func TestHandleDeleteAccountRequiresASession(t *testing.T) {
	srv, _ := newTestServer(t)

	res, raw := deleteAccount(t, srv.URL, nil)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no cookie: status = %d, want %d — body %s", res.StatusCode, http.StatusUnauthorized, raw)
	}
	assertErrorMessage(t, raw, msgNotAuthenticated)

	bogus := &http.Cookie{Name: sessionCookieName, Value: "not-a-session"}
	res, raw = deleteAccount(t, srv.URL, bogus)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bogus cookie: status = %d, want %d — body %s", res.StatusCode, http.StatusUnauthorized, raw)
	}
}

func TestHandleDeleteAccountWorksForAnOutsider(t *testing.T) {
	srv, pool := newTestServer(t)
	ctx := testContext(t)

	seedAccount(t, ctx, pool, testEmail, testPassword, true)
	cookie := login(t, srv.URL, testEmail, testPassword)

	res, raw := deleteAccount(t, srv.URL, cookie)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want %d — body %s", res.StatusCode, http.StatusNoContent, raw)
	}

	loginRes, loginRaw := postLogin(t, srv.URL, loginBody(testEmail, testPassword))
	if loginRes.StatusCode != http.StatusUnauthorized {
		t.Errorf("login status = %d, want %d — body %s", loginRes.StatusCode, http.StatusUnauthorized, loginRaw)
	}
}

func TestHandleDeleteAccountFreesTheEmailForAnInvitation(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)
	ctx := testContext(t)

	memberID := seedAccount(t, ctx, pool, testEmail, testPassword, true)
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, memberID); err != nil {
		t.Fatalf("could not admit the member: %v", err)
	}
	cookie := login(t, baseURL, testEmail, testPassword)

	status, raw := send(t, http.MethodPost, baseURL+"/v1/invitations", `{"email":"`+testEmail+`"}`, true)
	if status != http.StatusConflict {
		t.Fatalf("before deletion: status = %d, want %d — body %s", status, http.StatusConflict, raw)
	}

	res, raw := deleteAccount(t, baseURL, cookie)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: status = %d, want %d — body %s", res.StatusCode, http.StatusNoContent, raw)
	}

	invite(t, baseURL, testEmail)
}

func TestHandleDeleteAccountFreesTheEmailForRegistration(t *testing.T) {
	srv, pool := newTestServer(t)
	ctx := testContext(t)

	oldID := seedAccount(t, ctx, pool, testEmail, testPassword, true)
	cookie := login(t, srv.URL, testEmail, testPassword)

	res, raw := deleteAccount(t, srv.URL, cookie)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: status = %d, want %d — body %s", res.StatusCode, http.StatusNoContent, raw)
	}

	body := `{"name":"Pedro","email":"` + testEmail + `","password":"` + testPassword + `"}`
	status, raw, _ := postUser(t, srv.URL, body)
	if status != http.StatusCreated {
		t.Fatalf("register: status = %d, want %d — body %s", status, http.StatusCreated, raw)
	}

	var created userDetail
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatalf("could not decode the response %s: %v", raw, err)
	}
	if created.ID == oldID {
		t.Error("the new account reused the deleted account's id")
	}
}

func TestHandleMeRefusesADeletedAccount(t *testing.T) {
	srv, pool := newTestServer(t)
	ctx := testContext(t)

	id := seedAccount(t, ctx, pool, testEmail, testPassword, true)
	cookie := login(t, srv.URL, testEmail, testPassword)

	if _, err := pool.Exec(ctx, `UPDATE users SET active = false WHERE id = $1`, id); err != nil {
		t.Fatalf("could not deactivate the account: %v", err)
	}

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/v1/auth/me", nil)
	if err != nil {
		t.Fatalf("could not build the request: %v", err)
	}
	req.AddCookie(cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /v1/auth/me: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", res.StatusCode, http.StatusUnauthorized)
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
}
