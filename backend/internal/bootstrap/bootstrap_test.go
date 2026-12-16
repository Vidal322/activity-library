package bootstrap_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Vidal322/activity-library/internal/auth"
	"github.com/Vidal322/activity-library/internal/bootstrap"
	"github.com/Vidal322/activity-library/internal/config"
	"github.com/Vidal322/activity-library/internal/store"
	"github.com/Vidal322/activity-library/internal/testutil"
)

func setup(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()

	pool := testutil.RequirePool(t)
	testutil.Truncate(t, pool)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)

	return pool, ctx
}

func fixed(a config.BootstrapAdmin) func() (config.BootstrapAdmin, error) {
	return func() (config.BootstrapAdmin, error) { return a, nil }
}

func countUsers(t *testing.T, pool *pgxpool.Pool, ctx context.Context, where string) int {
	t.Helper()

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE `+where).Scan(&n); err != nil {
		t.Fatalf("count users: %v", err)
	}

	return n
}

func TestRunCreatesTheFirstAdmin(t *testing.T) {
	pool, ctx := setup(t)

	user, created, err := bootstrap.Run(ctx, pool, fixed(config.BootstrapAdmin{
		Name: "  Ana Marques ", Email: " ana@example.test ", Password: "correct horse battery",
	}))
	if err != nil || !created {
		t.Fatalf("Run = %v, %v, want created", created, err)
	}
	if user.Role != "admin" || !user.Active || user.Name != "Ana Marques" || user.Email != "ana@example.test" {
		t.Errorf("unexpected admin %+v", user)
	}
	if ok, err := auth.Verify("correct horse battery", user.PassHash); err != nil || !ok {
		t.Errorf("Verify = %v, %v, want true, nil", ok, err)
	}
	if n := countUsers(t, pool, ctx, "true"); n != 1 {
		t.Errorf("%d users, want 1", n)
	}
}

func TestRunTwiceCreatesOneAdmin(t *testing.T) {
	pool, ctx := setup(t)

	first, created, err := bootstrap.Run(ctx, pool, fixed(config.BootstrapAdmin{
		Name: "Ana", Email: "ana@example.test", Password: "correct horse battery",
	}))
	if err != nil || !created {
		t.Fatalf("first Run = %v, %v", created, err)
	}

	_, created, err = bootstrap.Run(ctx, pool, fixed(config.BootstrapAdmin{
		Name: "Other", Email: "other@example.test", Password: "another password",
	}))
	if err != nil || created {
		t.Fatalf("second Run = %v, %v, want not created, nil", created, err)
	}

	if n := countUsers(t, pool, ctx, "true"); n != 1 {
		t.Errorf("%d users, want 1", n)
	}

	var email, hash string
	if err := pool.QueryRow(ctx, `SELECT email, pass_hash FROM users`).Scan(&email, &hash); err != nil {
		t.Fatal(err)
	}
	if email != "ana@example.test" || hash != first.PassHash {
		t.Errorf("the first admin changed to %q", email)
	}
}

func TestRunLeavesANonEmptyDatabaseUntouched(t *testing.T) {
	pool, ctx := setup(t)

	if _, err := pool.Exec(ctx,
		`INSERT INTO users (name, email, pass_hash, role) VALUES ('Member', 'm@example.test', 'h', 'member')`); err != nil {
		t.Fatal(err)
	}

	snapshot := func() string {
		var s string
		err := pool.QueryRow(ctx,
			`SELECT coalesce(string_agg(concat_ws('|', id, name, email, pass_hash, role, active, updated_at), ';'), '') FROM users`).Scan(&s)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	before := snapshot()

	_, created, err := bootstrap.Run(ctx, pool, func() (config.BootstrapAdmin, error) {
		t.Error("loader called")
		return config.BootstrapAdmin{}, errors.New("loader called")
	})
	if err != nil || created {
		t.Fatalf("Run = %v, %v, want not created, nil", created, err)
	}
	if after := snapshot(); after != before {
		t.Errorf("users changed: %q -> %q", before, after)
	}
}

func TestRunDoesNotReopenWhenNoAdminRemains(t *testing.T) {
	pool, ctx := setup(t)

	if _, err := pool.Exec(ctx,
		`INSERT INTO users (name, email, pass_hash, role, active) VALUES ('Gone', 'g@example.test', 'h', 'outsider', false)`); err != nil {
		t.Fatal(err)
	}

	_, created, err := bootstrap.Run(ctx, pool, fixed(config.BootstrapAdmin{
		Name: "Ana", Email: "ana@example.test", Password: "correct horse battery",
	}))
	if err != nil || created {
		t.Fatalf("Run = %v, %v, want not created, nil", created, err)
	}
	if n := countUsers(t, pool, ctx, "role = 'admin'"); n != 0 {
		t.Errorf("%d admins, want 0", n)
	}
}

func TestRunAfterSeedIsANoOp(t *testing.T) {
	pool, ctx := setup(t)

	if err := store.Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}
	before := countUsers(t, pool, ctx, "true")

	_, created, err := bootstrap.Run(ctx, pool, fixed(config.BootstrapAdmin{
		Name: "Ana", Email: "boot@example.test", Password: "correct horse battery",
	}))
	if err != nil || created {
		t.Fatalf("Run = %v, %v, want not created, nil", created, err)
	}
	if n := countUsers(t, pool, ctx, "true"); n != before {
		t.Errorf("%d users, want %d", n, before)
	}
}

func TestRunRejectsAnInvalidAdmin(t *testing.T) {
	tests := map[string]config.BootstrapAdmin{
		"blank name":     {Name: "   ", Email: "ana@example.test", Password: "correct horse battery"},
		"bad email":      {Name: "Ana", Email: "not-an-email", Password: "correct horse battery"},
		"short password": {Name: "Ana", Email: "ana@example.test", Password: "short12"},
		"long name":      {Name: strings.Repeat("é", 101), Email: "ana@example.test", Password: "correct horse battery"},
	}

	for name, admin := range tests {
		t.Run(name, func(t *testing.T) {
			pool, ctx := setup(t)

			_, created, err := bootstrap.Run(ctx, pool, fixed(admin))
			if created || !errors.Is(err, bootstrap.ErrInvalidAdmin) {
				t.Fatalf("Run = %v, %v, want ErrInvalidAdmin", created, err)
			}
			if n := countUsers(t, pool, ctx, "true"); n != 0 {
				t.Errorf("%d users, want 0", n)
			}
		})
	}
}

func TestRunReportsALoaderError(t *testing.T) {
	pool, ctx := setup(t)

	boom := errors.New("boom")
	_, created, err := bootstrap.Run(ctx, pool, func() (config.BootstrapAdmin, error) {
		return config.BootstrapAdmin{}, boom
	})
	if created || !errors.Is(err, boom) {
		t.Fatalf("Run = %v, %v, want the loader error", created, err)
	}
	if n := countUsers(t, pool, ctx, "true"); n != 0 {
		t.Errorf("%d users, want 0", n)
	}
}
