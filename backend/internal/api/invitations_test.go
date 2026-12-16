package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Vidal322/activity-library/internal/auth"
	"github.com/Vidal322/activity-library/internal/mail"
)

// These tests drive the invitation endpoints over a real socket. Creating and
// revoking sit behind requireAdmin, so most of them promote the seeded session
// account first; looking up and accepting are public, and are called without a
// cookie to prove it.

// newAdminTestServer is newAuthedTestServer with the session account promoted
// to admin.
func newAdminTestServer(t *testing.T) (string, *pgxpool.Pool) {
	t.Helper()

	srv, pool := newAuthedTestServer(t)

	if _, err := pool.Exec(testContext(t),
		`UPDATE users SET role = 'admin' WHERE id = $1`, testSessionUserID,
	); err != nil {
		t.Fatalf("could not promote the session account: %v", err)
	}

	return srv.URL, pool
}

// send performs one request and returns the status and the raw body. A
// session cookie is added only when authed is true, so the public routes are
// exercised the way an invitee with no account reaches them.
func send(t *testing.T, method, url, body string, authed bool) (int, []byte) {
	t.Helper()

	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("could not build %s %s: %v", method, url, err)
	}
	req.Header.Set("Content-Type", "application/json")
	if authed {
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: testSessionToken})
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("could not read the response body: %v", err)
	}

	return res.StatusCode, raw
}

type invited struct {
	createdInvitation
	Token string
}

// invite creates an invitation through the endpoint and reads the raw token
// out of the email it sent, which is the only place it exists.
func invite(t *testing.T, baseURL, email string) invited {
	t.Helper()

	status, body := send(t, http.MethodPost, baseURL+"/v1/invitations", `{"email":"`+email+`"}`, true)
	if status != http.StatusCreated {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusCreated, body)
	}

	var got createdInvitation
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("could not decode the response %s: %v", body, err)
	}

	sent := sentMail(t, baseURL)
	if len(sent) == 0 {
		t.Fatal("no invitation email was sent")
	}

	return invited{got, tokenFromText(t, sent[len(sent)-1].Body)}
}

func tokenFromText(t *testing.T, text string) string {
	t.Helper()

	prefix := testAppBaseURL + "/invite#token="
	start := strings.Index(text, prefix)
	if start < 0 {
		t.Fatalf("no accept link in %q", text)
	}

	link := strings.Fields(text[start+len(prefix):])[0]
	token, err := url.QueryUnescape(link)
	if err != nil {
		t.Fatalf("could not unescape the token %q: %v", link, err)
	}

	return token
}

func acceptBody(token string) string {
	return `{"token":"` + token + `","name":"New Person","password":"` + testPassword + `"}`
}

func TestHandleCreateInvitationStoresTheMailedToken(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)

	got := invite(t, baseURL, "  new@example.test ")

	if got.Email != "new@example.test" {
		t.Errorf("Email = %q, want the trimmed address", got.Email)
	}
	if got.InvitedBy != testSessionUserID {
		t.Errorf("InvitedBy = %q, want the session account %q", got.InvitedBy, testSessionUserID)
	}
	if got.ExpiresAt.Sub(got.CreatedAt).Round(time.Minute) != testInvitationTTL {
		t.Errorf("ExpiresAt - CreatedAt = %v, want the configured %v", got.ExpiresAt.Sub(got.CreatedAt), testInvitationTTL)
	}

	// The mailed token must be the one whose hash was stored.
	var stored string
	if err := pool.QueryRow(testContext(t),
		`SELECT token_hash FROM invitations WHERE id = $1`, got.ID,
	).Scan(&stored); err != nil {
		t.Fatalf("could not read the invitation back: %v", err)
	}
	if stored != auth.HashToken(got.Token) {
		t.Error("the stored hash is not the hash of the mailed token")
	}
}

func TestHandleCreateInvitationSendsOneEmail(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	status, body := send(t, http.MethodPost, baseURL+"/v1/invitations", `{"email":"new@example.test"}`, true)
	if status != http.StatusCreated {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusCreated, body)
	}

	sent := sentMail(t, baseURL)
	if len(sent) != 1 {
		t.Fatalf("sent %d emails, want exactly 1: %+v", len(sent), sent)
	}
	if sent[0].To != "new@example.test" {
		t.Errorf("To = %q, want new@example.test", sent[0].To)
	}
	token := tokenFromText(t, sent[0].Body)

	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("could not decode the response %s: %v", body, err)
	}
	if got["email_sent"] != true {
		t.Errorf("email_sent = %v, want true", got["email_sent"])
	}
	if _, ok := got["accept_url"]; ok {
		t.Errorf("the response carries accept_url although the email was sent: %s", body)
	}
	if strings.Contains(string(body), token) {
		t.Errorf("the response carries the raw token although the email was sent: %s", body)
	}
}

func TestHandleCreateInvitationSurvivesAFailedEmail(t *testing.T) {
	failing := mail.NewRecorder(false)
	failing.Err = errors.New("smtp is down")

	srv, pool := newTestServerWithMailer(t, testConfig(), failing)
	seedSession(t, pool)
	if _, err := pool.Exec(testContext(t),
		`UPDATE users SET role = 'admin' WHERE id = $1`, testSessionUserID,
	); err != nil {
		t.Fatalf("could not promote the session account: %v", err)
	}

	status, body := send(t, http.MethodPost, srv.URL+"/v1/invitations", `{"email":"new@example.test"}`, true)
	if status != http.StatusCreated {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusCreated, body)
	}

	var got createdInvitation
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("could not decode the response %s: %v", body, err)
	}
	if got.EmailSent {
		t.Error("EmailSent = true, want false when the mailer fails")
	}
	if got.AcceptURL == "" {
		t.Fatalf("no accept_url fallback in %s", body)
	}

	token := tokenFromText(t, got.AcceptURL)
	status, body = send(t, http.MethodPost, srv.URL+"/v1/invitations/accept", acceptBody(token), false)
	if status != http.StatusCreated {
		t.Fatalf("accepting the fallback link: status = %d, want %d — body %s", status, http.StatusCreated, body)
	}
}

func TestNoInvitationResponseCarriesTheHash(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)

	created := invite(t, baseURL, "new@example.test")

	var hash string
	if err := pool.QueryRow(testContext(t),
		`SELECT token_hash FROM invitations WHERE id = $1`, created.ID,
	).Scan(&hash); err != nil {
		t.Fatalf("could not read the invitation back: %v", err)
	}

	_, lookup := send(t, http.MethodPost, baseURL+"/v1/invitations/lookup", `{"token":"`+created.Token+`"}`, false)
	_, revoke := send(t, http.MethodPost, baseURL+"/v1/invitations/"+created.ID+"/revoke", ``, true)

	for name, body := range map[string][]byte{"lookup": lookup, "revoke": revoke} {
		if strings.Contains(string(body), hash) {
			t.Errorf("the %s response carries the token hash: %s", name, body)
		}
	}
}

func TestHandleCreateInvitationIsForAdmins(t *testing.T) {
	srv, _ := newAuthedTestServer(t)

	status, body := send(t, http.MethodPost, srv.URL+"/v1/invitations", `{"email":"new@example.test"}`, true)
	if status != http.StatusForbidden {
		t.Fatalf("member: status = %d, want %d — body %s", status, http.StatusForbidden, body)
	}
	assertErrorMessage(t, body, msgNotAdmin)

	status, body = send(t, http.MethodPost, srv.URL+"/v1/invitations", `{"email":"new@example.test"}`, false)
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous: status = %d, want %d — body %s", status, http.StatusUnauthorized, body)
	}
}

func TestHandleCreateInvitationRefusesABadEmail(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	tests := []struct {
		body string
		want string
	}{
		{`{}`, "email is required"},
		{`{"email":"   "}`, "email is required"},
		{`{"email":"not an email"}`, "email is not a valid address"},
		{`{"email":"Name <new@example.test>"}`, "email is not a valid address"},
	}

	for _, tt := range tests {
		status, body := send(t, http.MethodPost, baseURL+"/v1/invitations", tt.body, true)
		if status != http.StatusUnprocessableEntity {
			t.Errorf("%s: status = %d, want %d — body %s", tt.body, status, http.StatusUnprocessableEntity, body)
			continue
		}
		assertErrorMessage(t, body, tt.want)
	}
}

func TestHandleCreateInvitationRefusesASecondOpenInvitation(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	invite(t, baseURL, "new@example.test")

	status, body := send(t, http.MethodPost, baseURL+"/v1/invitations", `{"email":"NEW@example.test"}`, true)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusConflict, body)
	}
	assertErrorMessage(t, body, "that email already has an open invitation")
}

func TestHandleCreateInvitationRefusesALiveMember(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)

	for _, u := range []struct{ email, role string }{
		{"member@example.test", "member"},
		{"admin@example.test", "admin"},
	} {
		if _, err := pool.Exec(testContext(t),
			`INSERT INTO users (name, email, pass_hash, role) VALUES ('Existing', $1, 'not-a-real-hash', $2)`,
			u.email, u.role,
		); err != nil {
			t.Fatalf("could not seed %s: %v", u.email, err)
		}
	}

	tests := []struct {
		name  string
		email string
	}{
		{"member", "member@example.test"},
		{"admin", "admin@example.test"},
		{"different case", "MEMBER@example.test"},
	}

	for _, tt := range tests {
		status, body := send(t, http.MethodPost, baseURL+"/v1/invitations", `{"email":"`+tt.email+`"}`, true)
		if status != http.StatusConflict {
			t.Errorf("%s: status = %d, want %d — body %s", tt.name, status, http.StatusConflict, body)
			continue
		}
		assertErrorMessage(t, body, "that email already belongs to a member")
	}
}

func TestHandleCreateInvitationAllowsAnInactiveAccount(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)

	if _, err := pool.Exec(testContext(t),
		`INSERT INTO users (name, email, pass_hash, role, active) VALUES ('Gone', 'gone@example.test', 'not-a-real-hash', 'member', false)`,
	); err != nil {
		t.Fatalf("could not seed the inactive account: %v", err)
	}

	invite(t, baseURL, "gone@example.test")
}

// TestHandleLookupInvitationIsPublicAndMinimal pins both halves of the route's
// contract: no session is needed, and nothing beyond the address and expiry is
// given to whoever holds the link.
func TestHandleLookupInvitationIsPublicAndMinimal(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	created := invite(t, baseURL, "new@example.test")

	status, body := send(t, http.MethodPost, baseURL+"/v1/invitations/lookup", `{"token":"`+created.Token+`"}`, false)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusOK, body)
	}

	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("could not decode the response %s: %v", body, err)
	}
	if got["email"] != "new@example.test" {
		t.Errorf("email = %v, want %q", got["email"], "new@example.test")
	}
	for key := range got {
		if key != "email" && key != "expires_at" {
			t.Errorf("the public preview carries %q, want only email and expires_at", key)
		}
	}
}

func TestHandleLookupInvitationRefuses(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	tests := []struct {
		name   string
		body   string
		status int
	}{
		{"unknown token", `{"token":"never-issued"}`, http.StatusNotFound},
		{"no token", `{}`, http.StatusUnprocessableEntity},
		{"malformed body", `not json`, http.StatusBadRequest},
	}

	for _, tt := range tests {
		status, body := send(t, http.MethodPost, baseURL+"/v1/invitations/lookup", tt.body, false)
		if status != tt.status {
			t.Errorf("%s: status = %d, want %d — body %s", tt.name, status, tt.status, body)
		}
	}
}

func TestHandleAcceptInvitationCreatesAMember(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	created := invite(t, baseURL, "new@example.test")

	status, body := send(t, http.MethodPost, baseURL+"/v1/invitations/accept", acceptBody(created.Token), false)
	if status != http.StatusCreated {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusCreated, body)
	}

	got := decodeUser(t, body)
	if got.Name != "New Person" {
		t.Errorf("Name = %q, want %q", got.Name, "New Person")
	}
	if got.Role != "member" {
		t.Errorf("Role = %q, want member", got.Role)
	}

	// The account has to be usable: the password given at accept time logs in
	// at the invited address.
	login(t, baseURL, "new@example.test", testPassword)
}

func TestHandleAcceptInvitationOnlyOnce(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	created := invite(t, baseURL, "new@example.test")

	if status, body := send(t, http.MethodPost, baseURL+"/v1/invitations/accept", acceptBody(created.Token), false); status != http.StatusCreated {
		t.Fatalf("first accept: status = %d, want %d — body %s", status, http.StatusCreated, body)
	}

	status, body := send(t, http.MethodPost, baseURL+"/v1/invitations/accept", acceptBody(created.Token), false)
	if status != http.StatusNotFound {
		t.Fatalf("second accept: status = %d, want %d — body %s", status, http.StatusNotFound, body)
	}
}

func TestHandleAcceptInvitationRefusesABadRequest(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	created := invite(t, baseURL, "new@example.test")

	tests := []struct {
		name string
		body string
		want string
	}{
		{"no token", `{"name":"New Person","password":"` + testPassword + `"}`, "token, name and password are required"},
		{"blank name", `{"token":"` + created.Token + `","name":"  ","password":"` + testPassword + `"}`, "token, name and password are required"},
		{"short password", `{"token":"` + created.Token + `","name":"New Person","password":"short"}`, "password must be at least 8 characters"},
	}

	for _, tt := range tests {
		status, body := send(t, http.MethodPost, baseURL+"/v1/invitations/accept", tt.body, false)
		if status != http.StatusUnprocessableEntity {
			t.Errorf("%s: status = %d, want %d — body %s", tt.name, status, http.StatusUnprocessableEntity, body)
			continue
		}
		assertErrorMessage(t, body, tt.want)
	}

	// None of the refusals may have used the invitation up.
	status, body := send(t, http.MethodPost, baseURL+"/v1/invitations/lookup", `{"token":"`+created.Token+`"}`, false)
	if status != http.StatusOK {
		t.Fatalf("the invitation stopped working after refused accepts: status = %d — body %s", status, body)
	}
}

func TestHandleRevokeInvitationRecordsTheAdmin(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	created := invite(t, baseURL, "new@example.test")

	status, body := send(t, http.MethodPost, baseURL+"/v1/invitations/"+created.ID+"/revoke", ``, true)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusOK, body)
	}

	var got invitationDetail
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("could not decode the response %s: %v", body, err)
	}
	if got.RevokedBy == nil || *got.RevokedBy != testSessionUserID {
		t.Errorf("RevokedBy = %v, want the session account %q", got.RevokedBy, testSessionUserID)
	}
	if got.RevokedAt == nil {
		t.Error("RevokedAt is nil, want the time of revocation")
	}

	// A revoked link must stop working for the invitee.
	status, body = send(t, http.MethodPost, baseURL+"/v1/invitations/accept", acceptBody(created.Token), false)
	if status != http.StatusNotFound {
		t.Fatalf("accept after revoke: status = %d, want %d — body %s", status, http.StatusNotFound, body)
	}
}

func TestHandleRevokeInvitationRefuses(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	created := invite(t, baseURL, "new@example.test")
	if status, body := send(t, http.MethodPost, baseURL+"/v1/invitations/"+created.ID+"/revoke", ``, true); status != http.StatusOK {
		t.Fatalf("first revoke: status = %d — body %s", status, body)
	}

	tests := []struct {
		name   string
		id     string
		status int
	}{
		{"already revoked", created.ID, http.StatusNotFound},
		{"unknown id", "10000000-0000-7000-8000-00000000dead", http.StatusNotFound},
		{"malformed id", "not-a-uuid", http.StatusBadRequest},
	}

	for _, tt := range tests {
		status, body := send(t, http.MethodPost, baseURL+"/v1/invitations/"+tt.id+"/revoke", ``, true)
		if status != tt.status {
			t.Errorf("%s: status = %d, want %d — body %s", tt.name, status, tt.status, body)
		}
	}
}

func TestHandleRevokeInvitationIsForAdmins(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)

	created := invite(t, baseURL, "new@example.test")

	if _, err := pool.Exec(testContext(t),
		`INSERT INTO users (name, email, pass_hash, role)
		 VALUES ('Other Admin', 'other-admin@example.test', 'not-a-real-hash', 'admin')`,
	); err != nil {
		t.Fatalf("could not seed a second admin: %v", err)
	}

	if _, err := pool.Exec(testContext(t),
		`UPDATE users SET role = 'member' WHERE id = $1`, testSessionUserID,
	); err != nil {
		t.Fatalf("could not demote the session account: %v", err)
	}

	status, body := send(t, http.MethodPost, baseURL+"/v1/invitations/"+created.ID+"/revoke", ``, true)
	if status != http.StatusForbidden {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusForbidden, body)
	}
}

type invitationsList struct {
	Invitations []invitationDetail `json:"invitations"`
}

func listInvitations(t *testing.T, baseURL string) (string, invitationsList) {
	t.Helper()

	status, raw := send(t, http.MethodGet, baseURL+"/v1/invitations", ``, true)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusOK, raw)
	}

	var got invitationsList
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("could not decode the response %s: %v", raw, err)
	}

	return string(raw), got
}

func TestHandleListInvitationsReturnsOnlyOpenInvitations(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)

	open := invite(t, baseURL, "open@example.test")
	revoked := invite(t, baseURL, "revoked@example.test")
	expired := invite(t, baseURL, "expired@example.test")
	accepted := invite(t, baseURL, "accepted@example.test")

	if status, body := send(t, http.MethodPost, baseURL+"/v1/invitations/"+revoked.ID+"/revoke", ``, true); status != http.StatusOK {
		t.Fatalf("revoke: status = %d, want %d — body %s", status, http.StatusOK, body)
	}
	if _, err := pool.Exec(testContext(t),
		`UPDATE invitations SET expires_at = now() - interval '1 minute' WHERE id = $1`, expired.ID,
	); err != nil {
		t.Fatalf("could not expire the invitation: %v", err)
	}
	if status, body := send(t, http.MethodPost, baseURL+"/v1/invitations/accept", acceptBody(accepted.Token), false); status != http.StatusCreated {
		t.Fatalf("accept: status = %d, want %d — body %s", status, http.StatusCreated, body)
	}

	raw, got := listInvitations(t, baseURL)

	if len(got.Invitations) != 1 {
		t.Fatalf("got %d invitations, want 1: %s", len(got.Invitations), raw)
	}

	inv := got.Invitations[0]
	if inv.ID != open.ID || inv.Email != "open@example.test" {
		t.Errorf("invitation = %s <%s>, want %s <%s>", inv.ID, inv.Email, open.ID, "open@example.test")
	}
	if inv.InvitedBy != testSessionUserID {
		t.Errorf("InvitedBy = %q, want %q", inv.InvitedBy, testSessionUserID)
	}
	if inv.ExpiresAt.IsZero() || inv.CreatedAt.IsZero() {
		t.Errorf("timestamps not returned: %+v", inv)
	}
}

func TestHandleListInvitationsCarriesNoSecret(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)

	created := invite(t, baseURL, "new@example.test")

	var hash string
	if err := pool.QueryRow(testContext(t),
		`SELECT token_hash FROM invitations WHERE id = $1`, created.ID,
	).Scan(&hash); err != nil {
		t.Fatalf("could not read the invitation back: %v", err)
	}

	raw, _ := listInvitations(t, baseURL)

	if strings.Contains(raw, created.Token) {
		t.Errorf("the list carries the raw token: %s", raw)
	}
	if strings.Contains(raw, hash) {
		t.Errorf("the list carries the token hash: %s", raw)
	}
}

func TestHandleListInvitationsIsAnEmptyArray(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	raw, _ := listInvitations(t, baseURL)

	if strings.TrimSpace(raw) != `{"invitations":[]}` {
		t.Errorf("body = %s, want an empty invitations array", raw)
	}
}

func TestHandleListInvitationsIsForAdmins(t *testing.T) {
	srv, _ := newAuthedTestServer(t)

	status, body := send(t, http.MethodGet, srv.URL+"/v1/invitations", ``, true)
	if status != http.StatusForbidden {
		t.Fatalf("member: status = %d, want %d — body %s", status, http.StatusForbidden, body)
	}
	assertErrorMessage(t, body, msgNotAdmin)

	status, body = send(t, http.MethodGet, srv.URL+"/v1/invitations", ``, false)
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous: status = %d, want %d — body %s", status, http.StatusUnauthorized, body)
	}
}
