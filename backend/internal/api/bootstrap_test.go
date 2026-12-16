package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Vidal322/activity-library/internal/bootstrap"
	"github.com/Vidal322/activity-library/internal/config"
)

func loaderFor(a config.BootstrapAdmin) func() (config.BootstrapAdmin, error) {
	return func() (config.BootstrapAdmin, error) { return a, nil }
}

func TestBootstrappedAdminCanSignIn(t *testing.T) {
	srv, pool := newTestServer(t)
	ctx := testContext(t)

	_, created, err := bootstrap.Run(ctx, pool, loaderFor(config.BootstrapAdmin{
		Name: "Ana Marques", Email: "ana@example.test", Password: "correct horse battery",
	}))
	if err != nil || !created {
		t.Fatalf("bootstrap.Run = %v, %v, want created", created, err)
	}

	cookie := login(t, srv.URL, "ana@example.test", "correct horse battery")

	res, body := getMe(t, srv.URL, cookie)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET /v1/auth/me status = %d, want 200 — body %s", res.StatusCode, body)
	}

	var me userDetail
	if err := json.Unmarshal(body, &me); err != nil {
		t.Fatalf("could not decode %s: %v", body, err)
	}
	if me.Role != "admin" {
		t.Errorf("role = %q, want admin", me.Role)
	}

	if status := sendWithCookie(t, http.MethodGet, srv.URL+"/v1/members", cookie); status != http.StatusOK {
		t.Errorf("GET /v1/members status = %d, want 200", status)
	}
}

func TestBootstrapTwiceLeavesOneWorkingAdmin(t *testing.T) {
	srv, pool := newTestServer(t)
	ctx := testContext(t)

	if _, created, err := bootstrap.Run(ctx, pool, loaderFor(config.BootstrapAdmin{
		Name: "Ana Marques", Email: "ana@example.test", Password: "correct horse battery",
	})); err != nil || !created {
		t.Fatalf("first bootstrap.Run = %v, %v, want created", created, err)
	}

	_, created, err := bootstrap.Run(ctx, pool, loaderFor(config.BootstrapAdmin{
		Name: "Other", Email: "other@example.test", Password: "another password",
	}))
	if err != nil || created {
		t.Fatalf("second bootstrap.Run = %v, %v, want not created, nil", created, err)
	}

	res, _ := postLogin(t, srv.URL, loginBody("other@example.test", "another password"))
	if res.StatusCode != http.StatusUnauthorized {
		t.Errorf("login as the second admin status = %d, want 401", res.StatusCode)
	}

	login(t, srv.URL, "ana@example.test", "correct horse battery")

	var admins int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE role = 'admin'`).Scan(&admins); err != nil {
		t.Fatal(err)
	}
	if admins != 1 {
		t.Errorf("%d admins, want 1", admins)
	}
}
