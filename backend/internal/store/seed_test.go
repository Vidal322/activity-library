package store_test

import (
	"testing"

	"github.com/Vidal322/activity-library/internal/auth"
	"github.com/Vidal322/activity-library/internal/store"
)

func TestSeedAdminCanSignIn(t *testing.T) {
	pool, ctx := usersTest(t)

	if err := store.Seed(ctx, pool); err != nil {
		t.Fatalf("seed: %v", err)
	}

	user, err := store.GetUserByEmail(ctx, pool, "ana@example.com")
	if err != nil {
		t.Fatalf("get seeded admin: %v", err)
	}
	if user.Role != "admin" || !user.Active {
		t.Errorf("seeded account has role %q, active %v, want an active admin", user.Role, user.Active)
	}

	ok, err := auth.Verify("password", user.PassHash)
	if err != nil || !ok {
		t.Errorf("Verify(password) = %v, %v, want true, nil", ok, err)
	}
}

func TestSeedTwiceKeepsOneAdmin(t *testing.T) {
	pool, ctx := usersTest(t)

	for range 2 {
		if err := store.Seed(ctx, pool); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE role = 'admin' AND active`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("%d active admins after seeding twice, want 1", n)
	}
}
