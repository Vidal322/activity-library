package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const testMemberID = "10000000-0000-7000-8000-0000000000c1"

func sendWithCookie(t *testing.T, method, url string, cookie *http.Cookie) int {
	t.Helper()

	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatalf("could not build %s %s: %v", method, url, err)
	}
	req.AddCookie(cookie)

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer res.Body.Close()
	io.Copy(io.Discard, res.Body)

	return res.StatusCode
}

func roleOf(t *testing.T, baseURL, id string) string {
	t.Helper()

	status, raw := send(t, http.MethodGet, baseURL+"/v1/users/"+id, ``, true)
	if status != http.StatusOK {
		t.Fatalf("read user: status = %d, want %d — body %s", status, http.StatusOK, raw)
	}

	var got userDetail
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("could not decode the user %s: %v", raw, err)
	}

	return got.Role
}

func TestHandleRemoveMemberEndsTheirSessionImmediately(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)
	ctx := testContext(t)

	memberID := seedAccount(t, ctx, pool, testEmail, testPassword, true)
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, memberID); err != nil {
		t.Fatalf("could not admit the member: %v", err)
	}
	cookie := login(t, baseURL, testEmail, testPassword)

	if status := sendWithCookie(t, http.MethodGet, baseURL+"/v1/games", cookie); status != http.StatusOK {
		t.Fatalf("before removal: status = %d, want %d", status, http.StatusOK)
	}

	status, raw := send(t, http.MethodDelete, baseURL+"/v1/members/"+memberID, ``, true)
	if status != http.StatusOK {
		t.Fatalf("remove: status = %d, want %d — body %s", status, http.StatusOK, raw)
	}

	if status := sendWithCookie(t, http.MethodGet, baseURL+"/v1/auth/me", cookie); status != http.StatusUnauthorized {
		t.Fatalf("after removal: status = %d, want %d", status, http.StatusUnauthorized)
	}
}

func TestHandleRemoveMemberKeepsTheirAuthorship(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)
	ctx := testContext(t)

	insertNamedAuthor(t, ctx, pool, testMemberID, "Rita Sousa")
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, testMemberID); err != nil {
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
		Authors:         []string{testMemberID},
	})

	status, raw := send(t, http.MethodDelete, baseURL+"/v1/members/"+testMemberID, ``, true)
	if status != http.StatusOK {
		t.Fatalf("remove: status = %d, want %d — body %s", status, http.StatusOK, raw)
	}

	var removed userDetail
	if err := json.Unmarshal(raw, &removed); err != nil {
		t.Fatalf("could not decode the response %s: %v", raw, err)
	}
	if removed.Role != "outsider" || !removed.Active {
		t.Errorf("role = %q, active = %v, want an active outsider", removed.Role, removed.Active)
	}

	status, raw = getGame(t, baseURL, testGamePublishedNewer)
	if status != http.StatusOK {
		t.Fatalf("read game: status = %d, want %d — body %s", status, http.StatusOK, raw)
	}

	var game gameDetail
	if err := json.Unmarshal(raw, &game); err != nil {
		t.Fatalf("could not decode the game %s: %v", raw, err)
	}
	if len(game.Authors) != 1 || game.Authors[0].ID != testMemberID || game.Authors[0].Name != "Rita Sousa" {
		t.Errorf("authors = %+v, want only Rita Sousa (%s)", game.Authors, testMemberID)
	}
}

func TestHandleRemoveMemberRefusesTheLastAdmin(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	status, raw := send(t, http.MethodDelete, baseURL+"/v1/members/"+testSessionUserID, ``, true)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusConflict, raw)
	}
	assertErrorMessage(t, raw, "the organization must keep at least one admin")

	if role := roleOf(t, baseURL, testSessionUserID); role != "admin" {
		t.Errorf("role = %q, want the admin left in place", role)
	}
}

func TestHandleRemoveMemberRefusesAnOutsider(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)

	insertNamedAuthor(t, testContext(t), pool, testMemberID, "Rita Sousa")

	status, raw := send(t, http.MethodDelete, baseURL+"/v1/members/"+testMemberID, ``, true)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusConflict, raw)
	}
	assertErrorMessage(t, raw, "that account is not a member of the organization")
}

func TestHandleRemoveMemberRefusesABadID(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	status, raw := send(t, http.MethodDelete, baseURL+"/v1/members/not-a-uuid", ``, true)
	if status != http.StatusBadRequest {
		t.Errorf("malformed: status = %d, want %d — body %s", status, http.StatusBadRequest, raw)
	}

	status, raw = send(t, http.MethodDelete, baseURL+"/v1/members/"+testMemberID, ``, true)
	if status != http.StatusNotFound {
		t.Errorf("unknown: status = %d, want %d — body %s", status, http.StatusNotFound, raw)
	}
}

func TestHandleRemoveMemberIsForAdmins(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	insertNamedAuthor(t, ctx, pool, testMemberID, "Rita Sousa")
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, testMemberID); err != nil {
		t.Fatalf("could not admit the member: %v", err)
	}

	status, raw := send(t, http.MethodDelete, srv.URL+"/v1/members/"+testMemberID, ``, true)
	if status != http.StatusForbidden {
		t.Fatalf("member: status = %d, want %d — body %s", status, http.StatusForbidden, raw)
	}
	assertErrorMessage(t, raw, msgNotAdmin)

	status, raw = send(t, http.MethodDelete, srv.URL+"/v1/members/"+testMemberID, ``, false)
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous: status = %d, want %d — body %s", status, http.StatusUnauthorized, raw)
	}

	if role := roleOf(t, srv.URL, testMemberID); role != "member" {
		t.Errorf("role = %q, want the member left in place", role)
	}
}

func setRole(t *testing.T, baseURL, id, role string, authed bool) (int, []byte) {
	t.Helper()

	return send(t, http.MethodPut, baseURL+"/v1/members/"+id+"/role", `{"role": "`+role+`"}`, authed)
}

func TestHandleSetMemberRolePromotes(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)
	ctx := testContext(t)

	insertNamedAuthor(t, ctx, pool, testMemberID, "Rita Sousa")
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, testMemberID); err != nil {
		t.Fatalf("could not admit the member: %v", err)
	}

	status, raw := setRole(t, baseURL, testMemberID, "admin", true)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusOK, raw)
	}

	var got userDetail
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("could not decode the response %s: %v", raw, err)
	}
	if got.ID != testMemberID || got.Role != "admin" {
		t.Errorf("got %q as %q, want %q as admin", got.ID, got.Role, testMemberID)
	}
}

func TestHandleSetMemberRoleDemotionEndsTheirSessionImmediately(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)
	ctx := testContext(t)

	adminID := seedAccount(t, ctx, pool, testEmail, testPassword, true)
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'admin' WHERE id = $1`, adminID); err != nil {
		t.Fatalf("could not promote the second admin: %v", err)
	}
	cookie := login(t, baseURL, testEmail, testPassword)

	if status := sendWithCookie(t, http.MethodGet, baseURL+"/v1/invitations", cookie); status != http.StatusOK {
		t.Fatalf("before demotion: status = %d, want %d", status, http.StatusOK)
	}

	status, raw := setRole(t, baseURL, adminID, "member", true)
	if status != http.StatusOK {
		t.Fatalf("demote: status = %d, want %d — body %s", status, http.StatusOK, raw)
	}

	if status := sendWithCookie(t, http.MethodGet, baseURL+"/v1/auth/me", cookie); status != http.StatusUnauthorized {
		t.Fatalf("after demotion: status = %d, want %d", status, http.StatusUnauthorized)
	}
	if role := roleOf(t, baseURL, adminID); role != "member" {
		t.Errorf("role = %q, want %q", role, "member")
	}
}

func TestHandleSetMemberRoleDemotingAMemberIsAConflict(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)
	ctx := testContext(t)

	insertNamedAuthor(t, ctx, pool, testMemberID, "Rita Sousa")
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, testMemberID); err != nil {
		t.Fatalf("could not admit the member: %v", err)
	}

	status, raw := setRole(t, baseURL, testMemberID, "member", true)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusConflict, raw)
	}
	assertErrorMessage(t, raw, "that account already has that role")
}

func TestHandleSetMemberRoleRefusesDemotingTheLastAdmin(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	status, raw := setRole(t, baseURL, testSessionUserID, "member", true)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusConflict, raw)
	}
	assertErrorMessage(t, raw, "the organization must keep at least one admin")

	if role := roleOf(t, baseURL, testSessionUserID); role != "admin" {
		t.Errorf("role = %q, want the admin left in place", role)
	}
}

func TestHandleSetMemberRoleRefusesAnOutsider(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)

	insertNamedAuthor(t, testContext(t), pool, testMemberID, "Rita Sousa")

	status, raw := setRole(t, baseURL, testMemberID, "admin", true)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusConflict, raw)
	}
	assertErrorMessage(t, raw, "that account is not a member of the organization")
}

func TestHandleSetMemberRoleRefusesABadRequest(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)
	ctx := testContext(t)

	insertNamedAuthor(t, ctx, pool, testMemberID, "Rita Sousa")
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, testMemberID); err != nil {
		t.Fatalf("could not admit the member: %v", err)
	}

	status, raw := setRole(t, baseURL, testMemberID, "outsider", true)
	if status != http.StatusUnprocessableEntity {
		t.Errorf("outsider role: status = %d, want %d — body %s", status, http.StatusUnprocessableEntity, raw)
	}
	assertErrorMessage(t, raw, "role must be member or admin")

	status, raw = send(t, http.MethodPut, baseURL+"/v1/members/"+testMemberID+"/role", `{"role": 1}`, true)
	if status != http.StatusBadRequest {
		t.Errorf("malformed body: status = %d, want %d — body %s", status, http.StatusBadRequest, raw)
	}

	status, raw = setRole(t, baseURL, "not-a-uuid", "admin", true)
	if status != http.StatusBadRequest {
		t.Errorf("malformed id: status = %d, want %d — body %s", status, http.StatusBadRequest, raw)
	}

	status, raw = setRole(t, baseURL, "10000000-0000-7000-8000-0000000000c2", "admin", true)
	if status != http.StatusNotFound {
		t.Errorf("unknown: status = %d, want %d — body %s", status, http.StatusNotFound, raw)
	}

	if role := roleOf(t, baseURL, testMemberID); role != "member" {
		t.Errorf("role = %q, want the member left in place", role)
	}
}

func TestHandleSetMemberRoleIsForAdmins(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	insertNamedAuthor(t, ctx, pool, testMemberID, "Rita Sousa")
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, testMemberID); err != nil {
		t.Fatalf("could not admit the member: %v", err)
	}

	status, raw := setRole(t, srv.URL, testSessionUserID, "admin", true)
	if status != http.StatusForbidden {
		t.Fatalf("member: status = %d, want %d — body %s", status, http.StatusForbidden, raw)
	}
	assertErrorMessage(t, raw, msgNotAdmin)

	status, raw = setRole(t, srv.URL, testMemberID, "admin", false)
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous: status = %d, want %d — body %s", status, http.StatusUnauthorized, raw)
	}

	if role := roleOf(t, srv.URL, testSessionUserID); role != "member" {
		t.Errorf("role = %q, want the caller unable to promote themselves", role)
	}
}

func listMembers(t *testing.T, baseURL string) (string, memberList) {
	t.Helper()

	status, raw := send(t, http.MethodGet, baseURL+"/v1/members", ``, true)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusOK, raw)
	}

	var got memberList
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("could not decode the response %s: %v", raw, err)
	}

	return string(raw), got
}

func TestHandleListMembersReturnsTheOrganization(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)
	ctx := testContext(t)

	insertNamedAuthor(t, ctx, pool, testMemberID, "Rita Sousa")
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, testMemberID); err != nil {
		t.Fatalf("could not admit the member: %v", err)
	}
	insertNamedAuthor(t, ctx, pool, "10000000-0000-7000-8000-0000000000c2", "Rui Costa")

	raw, got := listMembers(t, baseURL)

	if len(got.Members) != 2 {
		t.Fatalf("got %d members, want 2 — body %s", len(got.Members), raw)
	}
	if got.Members[0].ID != testMemberID || got.Members[0].Role != "member" {
		t.Errorf("members[0] = %+v, want Rita as member", got.Members[0])
	}
	if got.Members[0].Email != testMemberID+"@example.test" {
		t.Errorf("members[0].email = %q, want %q", got.Members[0].Email, testMemberID+"@example.test")
	}
	if got.Members[1].ID != testSessionUserID || got.Members[1].Role != "admin" {
		t.Errorf("members[1] = %+v, want the session admin", got.Members[1])
	}
	if strings.Contains(raw, "pass_hash") || strings.Contains(raw, "not-a-real-hash") {
		t.Errorf("body leaks the password hash: %s", raw)
	}
}

func TestHandleListMembersDropsARemovedMember(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)
	ctx := testContext(t)

	insertNamedAuthor(t, ctx, pool, testMemberID, "Rita Sousa")
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, testMemberID); err != nil {
		t.Fatalf("could not admit the member: %v", err)
	}

	if status, raw := send(t, http.MethodDelete, baseURL+"/v1/members/"+testMemberID, ``, true); status != http.StatusOK {
		t.Fatalf("remove: status = %d, want %d — body %s", status, http.StatusOK, raw)
	}

	raw, got := listMembers(t, baseURL)
	if len(got.Members) != 1 || got.Members[0].ID != testSessionUserID {
		t.Errorf("members = %s, want only the session admin", raw)
	}
}

func TestHandleListMembersIsForAdmins(t *testing.T) {
	srv, _ := newAuthedTestServer(t)

	status, raw := send(t, http.MethodGet, srv.URL+"/v1/members", ``, true)
	if status != http.StatusForbidden {
		t.Fatalf("member: status = %d, want %d — body %s", status, http.StatusForbidden, raw)
	}
	assertErrorMessage(t, raw, msgNotAdmin)

	status, raw = send(t, http.MethodGet, srv.URL+"/v1/members", ``, false)
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous: status = %d, want %d — body %s", status, http.StatusUnauthorized, raw)
	}
}
