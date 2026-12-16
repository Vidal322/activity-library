package store_test

import (
	"context"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Vidal322/activity-library/internal/store"
)

func countUsersWhere(t *testing.T, pool *pgxpool.Pool, ctx context.Context, where string) int {
	t.Helper()

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE `+where).Scan(&n); err != nil {
		t.Fatalf("count users: %v", err)
	}

	return n
}

func TestHasUsersOnAnEmptyTable(t *testing.T) {
	pool, ctx := usersTest(t)

	has, err := store.HasUsers(ctx, pool)
	if err != nil || has {
		t.Errorf("HasUsers = %v, %v, want false, nil", has, err)
	}
}

func TestHasUsersCountsInactiveAccounts(t *testing.T) {
	pool, ctx := usersTest(t)

	insertUser(t, pool, ctx, "Gone", "gone@example.test", "outsider", nil)
	if _, err := pool.Exec(ctx, `UPDATE users SET active = false`); err != nil {
		t.Fatal(err)
	}

	has, err := store.HasUsers(ctx, pool)
	if err != nil || !has {
		t.Errorf("HasUsers = %v, %v, want true, nil", has, err)
	}
}

func TestCreateFirstAdminOnAnEmptyTable(t *testing.T) {
	pool, ctx := usersTest(t)

	user, created, err := store.CreateFirstAdmin(ctx, pool, "Ana Marques", "ana@example.test", "hash")
	if err != nil || !created {
		t.Fatalf("CreateFirstAdmin = %v, %v, want created", created, err)
	}
	if user.Role != "admin" || !user.Active || user.Name != "Ana Marques" ||
		user.Email != "ana@example.test" || user.PassHash != "hash" {
		t.Errorf("unexpected admin %+v", user)
	}
	if n := countUsersWhere(t, pool, ctx, "true"); n != 1 {
		t.Errorf("%d users, want 1", n)
	}
}

func TestCreateFirstAdminIsANoOpWhenAnAccountExists(t *testing.T) {
	pool, ctx := usersTest(t)

	id := insertUser(t, pool, ctx, "Member", "member@example.test", "member", nil)

	_, created, err := store.CreateFirstAdmin(ctx, pool, "Ana", "ana@example.test", "hash")
	if err != nil || created {
		t.Fatalf("CreateFirstAdmin = %v, %v, want not created, nil", created, err)
	}
	if n := countUsersWhere(t, pool, ctx, "true"); n != 1 {
		t.Errorf("%d users, want 1", n)
	}
	if n := countUsersWhere(t, pool, ctx, "role = 'member' AND id = '"+id+"'"); n != 1 {
		t.Errorf("the member row changed")
	}
}

func TestCreateFirstAdminIsANoOpWithOnlyADeletedAccount(t *testing.T) {
	pool, ctx := usersTest(t)

	insertUser(t, pool, ctx, "Gone", "gone@example.test", "outsider", nil)
	if _, err := pool.Exec(ctx, `UPDATE users SET active = false`); err != nil {
		t.Fatal(err)
	}

	_, created, err := store.CreateFirstAdmin(ctx, pool, "Ana", "ana@example.test", "hash")
	if err != nil || created {
		t.Fatalf("CreateFirstAdmin = %v, %v, want not created, nil", created, err)
	}
	if n := countUsersWhere(t, pool, ctx, "true"); n != 1 {
		t.Errorf("%d users, want 1", n)
	}
	if n := countUsersWhere(t, pool, ctx, "role = 'admin'"); n != 0 {
		t.Errorf("%d admins, want 0", n)
	}
}

func TestCreateFirstAdminRacesCreateOneAdmin(t *testing.T) {
	pool, ctx := usersTest(t)

	const racers = 4
	errs := make([]error, racers)
	created := make([]bool, racers)

	var wg sync.WaitGroup
	for i := range racers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			email := "race" + string(rune('0'+i)) + "@example.test"
			_, created[i], errs[i] = store.CreateFirstAdmin(ctx, pool, "Racer", email, "not-a-real-hash")
		}()
	}
	wg.Wait()

	won := 0
	for i := range racers {
		if errs[i] != nil {
			t.Errorf("racer %d failed with %v", i, errs[i])
		}
		if created[i] {
			won++
		}
	}
	if won != 1 {
		t.Errorf("%d racers created an admin, want 1", won)
	}
	if n := countUsersWhere(t, pool, ctx, "true"); n != 1 {
		t.Errorf("%d users, want 1", n)
	}
}
