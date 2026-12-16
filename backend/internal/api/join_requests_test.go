package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Vidal322/activity-library/internal/store"
)

func createJoinRequest(t *testing.T, baseURL, body string) joinRequestDetail {
	t.Helper()

	status, raw := send(t, http.MethodPost, baseURL+"/v1/joinrequests", body, true)
	if status != http.StatusCreated {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusCreated, raw)
	}

	var got joinRequestDetail
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("could not decode the response %s: %v", raw, err)
	}

	return got
}

func newOutsiderTestServer(t *testing.T) *httptest.Server {
	t.Helper()

	srv, pool := newAuthedTestServer(t)

	if _, err := pool.Exec(testContext(t),
		`UPDATE users SET role = 'outsider' WHERE id = $1`, testSessionUserID,
	); err != nil {
		t.Fatalf("could not make the session account an outsider: %v", err)
	}

	return srv
}

func TestHandleCreateJoinRequestReturnsThePendingRequest(t *testing.T) {
	srv := newOutsiderTestServer(t)

	got := createJoinRequest(t, srv.URL, `{"message":"  Posso entrar?  "}`)

	if got.ID == "" {
		t.Error("ID is empty, want the generated uuid")
	}
	if got.RequesterID != testSessionUserID {
		t.Errorf("RequesterID = %q, want the session account %q", got.RequesterID, testSessionUserID)
	}
	if got.Message != "Posso entrar?" {
		t.Errorf("Message = %q, want the trimmed message", got.Message)
	}
	if got.State != "pending" {
		t.Errorf("State = %q, want %q", got.State, "pending")
	}
	if got.CreatedAt.IsZero() {
		t.Error("CreatedAt is the zero time")
	}
	if got.DecidedBy != nil || got.DecidedAt != nil {
		t.Errorf("a fresh join request carries a decision: %+v", got)
	}
}

func TestHandleCreateJoinRequestAllowsNoMessage(t *testing.T) {
	srv := newOutsiderTestServer(t)

	got := createJoinRequest(t, srv.URL, `{}`)

	if got.Message != "" {
		t.Errorf("Message = %q, want empty", got.Message)
	}
}

func TestHandleCreateJoinRequestRequiresASession(t *testing.T) {
	srv := newOutsiderTestServer(t)

	status, body := send(t, http.MethodPost, srv.URL+"/v1/joinrequests", `{"message":"hi"}`, false)
	if status != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusUnauthorized, body)
	}
}

func TestHandleCreateJoinRequestRefusesALongMessage(t *testing.T) {
	srv := newOutsiderTestServer(t)

	body := `{"message":"` + strings.Repeat("é", maxJoinRequestMessage+1) + `"}`

	status, raw := send(t, http.MethodPost, srv.URL+"/v1/joinrequests", body, true)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusUnprocessableEntity, raw)
	}
	assertErrorMessage(t, raw, "message must not be longer than 1000 characters")
}

func TestHandleCreateJoinRequestAcceptsTheLongestMessage(t *testing.T) {
	srv := newOutsiderTestServer(t)

	createJoinRequest(t, srv.URL, `{"message":"`+strings.Repeat("é", maxJoinRequestMessage)+`"}`)
}

func TestHandleCreateJoinRequestRefusesABadBody(t *testing.T) {
	srv := newOutsiderTestServer(t)

	for _, body := range []string{``, `null`, `{"message":1}`, `{"msg":"hi"}`} {
		status, raw := send(t, http.MethodPost, srv.URL+"/v1/joinrequests", body, true)
		if status != http.StatusBadRequest {
			t.Errorf("%q: status = %d, want %d — body %s", body, status, http.StatusBadRequest, raw)
		}
	}
}

func TestHandleCreateJoinRequestRefusesASecondPendingRequest(t *testing.T) {
	srv := newOutsiderTestServer(t)

	createJoinRequest(t, srv.URL, `{"message":"first"}`)

	status, body := send(t, http.MethodPost, srv.URL+"/v1/joinrequests", `{"message":"second"}`, true)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusConflict, body)
	}
	assertErrorMessage(t, body, "you already have a pending join request")
}

func TestHandleCreateJoinRequestRefusesAMember(t *testing.T) {
	srv, _ := newAuthedTestServer(t)

	status, body := send(t, http.MethodPost, srv.URL+"/v1/joinrequests", `{"message":"hi"}`, true)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusConflict, body)
	}
	assertErrorMessage(t, body, "you are already a member of the organization")
}

func TestHandleCreateJoinRequestRefusesAnAdmin(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	status, body := send(t, http.MethodPost, baseURL+"/v1/joinrequests", `{"message":"hi"}`, true)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusConflict, body)
	}
	assertErrorMessage(t, body, "you are already a member of the organization")
}

func listPendingJoinRequests(t *testing.T, baseURL string) (string, pendingJoinRequestsResponse) {
	t.Helper()

	status, raw := send(t, http.MethodGet, baseURL+"/v1/joinrequests", ``, true)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusOK, raw)
	}

	var got pendingJoinRequestsResponse
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("could not decode the response %s: %v", raw, err)
	}

	return string(raw), got
}

func TestHandleListPendingJoinRequestsReturnsPendingRequests(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)

	outsiderID, joinReqID := seedOutsiderJoinRequest(t, pool)

	_, got := listPendingJoinRequests(t, baseURL)

	if len(got.JoinRequests) != 1 {
		t.Fatalf("got %d join requests, want 1: %+v", len(got.JoinRequests), got)
	}

	jr := got.JoinRequests[0]
	if jr.ID != joinReqID {
		t.Errorf("ID = %q, want %q", jr.ID, joinReqID)
	}
	if jr.RequesterID != outsiderID {
		t.Errorf("RequesterID = %q, want %q", jr.RequesterID, outsiderID)
	}
	if jr.RequesterName != "Rui Costa" {
		t.Errorf("RequesterName = %q, want %q", jr.RequesterName, "Rui Costa")
	}
	if jr.RequesterEmail != "rui@example.test" {
		t.Errorf("RequesterEmail = %q, want %q", jr.RequesterEmail, "rui@example.test")
	}
	if jr.Message != "Posso entrar?" || jr.State != "pending" {
		t.Errorf("join request fields not returned: %+v", jr)
	}
}

func TestHandleListPendingJoinRequestsIsAnEmptyArray(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	raw, _ := listPendingJoinRequests(t, baseURL)

	if strings.TrimSpace(raw) != `{"join_requests":[]}` {
		t.Errorf("body = %s, want an empty join_requests array", raw)
	}
}

func TestHandleListPendingJoinRequestsIsForAdmins(t *testing.T) {
	srv, _ := newAuthedTestServer(t)

	status, body := send(t, http.MethodGet, srv.URL+"/v1/joinrequests", ``, true)
	if status != http.StatusForbidden {
		t.Fatalf("outsider: status = %d, want %d — body %s", status, http.StatusForbidden, body)
	}
	assertErrorMessage(t, body, msgNotAdmin)

	status, body = send(t, http.MethodGet, srv.URL+"/v1/joinrequests", ``, false)
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous: status = %d, want %d — body %s", status, http.StatusUnauthorized, body)
	}
}

func seedOutsiderJoinRequest(t *testing.T, pool *pgxpool.Pool) (string, string) {
	t.Helper()

	ctx := testContext(t)

	var outsiderID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO users (name, email, pass_hash)
		 VALUES ('Rui Costa', 'rui@example.test', 'not-a-real-hash')
		 RETURNING id`,
	).Scan(&outsiderID); err != nil {
		t.Fatalf("could not seed the outsider: %v", err)
	}

	joinReq, err := store.CreateJoinRequest(ctx, pool, outsiderID, "Posso entrar?")
	if err != nil {
		t.Fatalf("could not seed the join request: %v", err)
	}

	return outsiderID, joinReq.ID
}

func TestHandleAcceptJoinRequestApprovesAndPromotes(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)

	outsiderID, joinReqID := seedOutsiderJoinRequest(t, pool)

	status, raw := send(t, http.MethodPost, baseURL+"/v1/joinrequests/"+joinReqID+"/accept", ``, true)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusOK, raw)
	}

	var got joinRequestDetail
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("could not decode the response %s: %v", raw, err)
	}

	if got.ID != joinReqID {
		t.Errorf("ID = %q, want %q", got.ID, joinReqID)
	}
	if got.State != "approved" {
		t.Errorf("State = %q, want %q", got.State, "approved")
	}
	if got.DecidedBy == nil || *got.DecidedBy != testSessionUserID {
		t.Errorf("DecidedBy = %v, want the session account %q", got.DecidedBy, testSessionUserID)
	}
	if got.DecidedAt == nil {
		t.Error("DecidedAt is nil, want the decision time")
	}

	var role string
	if err := pool.QueryRow(testContext(t),
		`SELECT role FROM users WHERE id = $1`, outsiderID,
	).Scan(&role); err != nil {
		t.Fatalf("could not read the requester back: %v", err)
	}
	if role != "member" {
		t.Errorf("requester role = %q, want %q", role, "member")
	}
}

func TestHandleAcceptJoinRequestOnlyDecidesOnce(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)

	_, joinReqID := seedOutsiderJoinRequest(t, pool)

	status, raw := send(t, http.MethodPost, baseURL+"/v1/joinrequests/"+joinReqID+"/accept", ``, true)
	if status != http.StatusOK {
		t.Fatalf("first: status = %d, want %d — body %s", status, http.StatusOK, raw)
	}

	status, raw = send(t, http.MethodPost, baseURL+"/v1/joinrequests/"+joinReqID+"/accept", ``, true)
	if status != http.StatusNotFound {
		t.Fatalf("second: status = %d, want %d — body %s", status, http.StatusNotFound, raw)
	}
}

func TestHandleAcceptJoinRequestRefusesABadID(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	status, raw := send(t, http.MethodPost, baseURL+"/v1/joinrequests/not-a-uuid/accept", ``, true)
	if status != http.StatusBadRequest {
		t.Errorf("malformed: status = %d, want %d — body %s", status, http.StatusBadRequest, raw)
	}

	status, raw = send(t, http.MethodPost, baseURL+"/v1/joinrequests/10000000-0000-7000-8000-0000000000aa/accept", ``, true)
	if status != http.StatusNotFound {
		t.Errorf("unknown: status = %d, want %d — body %s", status, http.StatusNotFound, raw)
	}
}

func TestHandleAcceptJoinRequestIsForAdmins(t *testing.T) {
	srv, pool := newAuthedTestServer(t)

	outsiderID, joinReqID := seedOutsiderJoinRequest(t, pool)

	status, body := send(t, http.MethodPost, srv.URL+"/v1/joinrequests/"+joinReqID+"/accept", ``, true)
	if status != http.StatusForbidden {
		t.Fatalf("outsider: status = %d, want %d — body %s", status, http.StatusForbidden, body)
	}
	assertErrorMessage(t, body, msgNotAdmin)

	status, body = send(t, http.MethodPost, srv.URL+"/v1/joinrequests/"+joinReqID+"/accept", ``, false)
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous: status = %d, want %d — body %s", status, http.StatusUnauthorized, body)
	}

	var role string
	if err := pool.QueryRow(testContext(t),
		`SELECT role FROM users WHERE id = $1`, outsiderID,
	).Scan(&role); err != nil {
		t.Fatalf("could not read the requester back: %v", err)
	}
	if role != "outsider" {
		t.Errorf("requester role = %q, want %q", role, "outsider")
	}
}

func TestHandleRejectJoinRequestRejectsWithoutPromoting(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)

	outsiderID, joinReqID := seedOutsiderJoinRequest(t, pool)

	status, raw := send(t, http.MethodPost, baseURL+"/v1/joinrequests/"+joinReqID+"/reject", ``, true)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want %d — body %s", status, http.StatusOK, raw)
	}

	var got joinRequestDetail
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("could not decode the response %s: %v", raw, err)
	}

	if got.ID != joinReqID {
		t.Errorf("ID = %q, want %q", got.ID, joinReqID)
	}
	if got.State != "rejected" {
		t.Errorf("State = %q, want %q", got.State, "rejected")
	}
	if got.DecidedBy == nil || *got.DecidedBy != testSessionUserID {
		t.Errorf("DecidedBy = %v, want the session account %q", got.DecidedBy, testSessionUserID)
	}
	if got.DecidedAt == nil {
		t.Error("DecidedAt is nil, want the decision time")
	}

	var role string
	if err := pool.QueryRow(testContext(t),
		`SELECT role FROM users WHERE id = $1`, outsiderID,
	).Scan(&role); err != nil {
		t.Fatalf("could not read the requester back: %v", err)
	}
	if role != "outsider" {
		t.Errorf("requester role = %q, want %q", role, "outsider")
	}
}

func TestHandleRejectJoinRequestOnlyDecidesOnce(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)

	_, joinReqID := seedOutsiderJoinRequest(t, pool)

	status, raw := send(t, http.MethodPost, baseURL+"/v1/joinrequests/"+joinReqID+"/reject", ``, true)
	if status != http.StatusOK {
		t.Fatalf("first: status = %d, want %d — body %s", status, http.StatusOK, raw)
	}

	status, raw = send(t, http.MethodPost, baseURL+"/v1/joinrequests/"+joinReqID+"/reject", ``, true)
	if status != http.StatusNotFound {
		t.Fatalf("second: status = %d, want %d — body %s", status, http.StatusNotFound, raw)
	}

	status, raw = send(t, http.MethodPost, baseURL+"/v1/joinrequests/"+joinReqID+"/accept", ``, true)
	if status != http.StatusNotFound {
		t.Fatalf("accept after reject: status = %d, want %d — body %s", status, http.StatusNotFound, raw)
	}
}

func TestHandleRejectJoinRequestRefusesABadID(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	status, raw := send(t, http.MethodPost, baseURL+"/v1/joinrequests/not-a-uuid/reject", ``, true)
	if status != http.StatusBadRequest {
		t.Errorf("malformed: status = %d, want %d — body %s", status, http.StatusBadRequest, raw)
	}

	status, raw = send(t, http.MethodPost, baseURL+"/v1/joinrequests/10000000-0000-7000-8000-0000000000aa/reject", ``, true)
	if status != http.StatusNotFound {
		t.Errorf("unknown: status = %d, want %d — body %s", status, http.StatusNotFound, raw)
	}
}

func TestHandleRejectJoinRequestIsForAdmins(t *testing.T) {
	srv, pool := newAuthedTestServer(t)

	_, joinReqID := seedOutsiderJoinRequest(t, pool)

	status, body := send(t, http.MethodPost, srv.URL+"/v1/joinrequests/"+joinReqID+"/reject", ``, true)
	if status != http.StatusForbidden {
		t.Fatalf("outsider: status = %d, want %d — body %s", status, http.StatusForbidden, body)
	}
	assertErrorMessage(t, body, msgNotAdmin)

	status, body = send(t, http.MethodPost, srv.URL+"/v1/joinrequests/"+joinReqID+"/reject", ``, false)
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous: status = %d, want %d — body %s", status, http.StatusUnauthorized, body)
	}

	var state string
	if err := pool.QueryRow(testContext(t),
		`SELECT state FROM join_requests WHERE id = $1`, joinReqID,
	).Scan(&state); err != nil {
		t.Fatalf("could not read the join request back: %v", err)
	}
	if state != "pending" {
		t.Errorf("state = %q, want %q", state, "pending")
	}
}
