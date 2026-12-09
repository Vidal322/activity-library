package store_test

import (
	"errors"
	"testing"

	"github.com/Vidal322/activity-library/internal/store"
)

func assertRole(t *testing.T, got store.User, err error, want string) {
	t.Helper()

	if err != nil {
		t.Fatalf("could not read the account back: %v", err)
	}
	if got.Role != want {
		t.Errorf("role = %q, want %q", got.Role, want)
	}
}

func TestRemoveMemberMakesThemAnOutsider(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "member", nil)

	removed, err := store.RemoveMember(ctx, pool, ana)
	if err != nil {
		t.Fatalf("could not remove the member: %v", err)
	}
	if removed.ID != ana || removed.Role != "outsider" {
		t.Errorf("returned %q with role %q, want %q as outsider", removed.ID, removed.Role, ana)
	}

	stored, err := store.GetUserByID(ctx, pool, ana)
	assertRole(t, stored, err, "outsider")
	if !stored.Active {
		t.Error("the account was deactivated, want removal to leave it alive")
	}
}

func TestRemoveMemberRevokesTheirSessions(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "member", nil)
	bruno := insertUser(t, pool, ctx, "Bruno Costa", "bruno@example.test", "admin", nil)
	newSession(t, pool, ctx, ana, "hash-ana")
	newSession(t, pool, ctx, bruno, "hash-bruno")

	if _, err := store.RemoveMember(ctx, pool, ana); err != nil {
		t.Fatalf("could not remove the member: %v", err)
	}

	if _, err := store.GetSession(ctx, pool, "hash-ana"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("error = %v, want store.ErrNotFound for the removed member's session", err)
	}
	if _, err := store.GetSession(ctx, pool, "hash-bruno"); err != nil {
		t.Errorf("an unrelated session was revoked: %v", err)
	}
}

func TestRemoveMemberRemovesAnAdminWhileAnotherRemains(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "admin", nil)
	insertUser(t, pool, ctx, "Bruno Costa", "bruno@example.test", "admin", nil)

	if _, err := store.RemoveMember(ctx, pool, ana); err != nil {
		t.Fatalf("could not remove the admin: %v", err)
	}

	stored, err := store.GetUserByID(ctx, pool, ana)
	assertRole(t, stored, err, "outsider")
}

func TestRemoveMemberRefusesTheLastAdmin(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "admin", nil)
	insertUser(t, pool, ctx, "Bruno Costa", "bruno@example.test", "member", nil)
	newSession(t, pool, ctx, ana, "hash-ana")

	_, err := store.RemoveMember(ctx, pool, ana)
	assertConstraint(t, err, store.ErrConflict, "users_last_admin")

	stored, err := store.GetUserByID(ctx, pool, ana)
	assertRole(t, stored, err, "admin")
	if _, err := store.GetSession(ctx, pool, "hash-ana"); err != nil {
		t.Errorf("the refused removal still revoked the session: %v", err)
	}
}

func TestRemoveMemberIgnoresADeletedAdminWhenCounting(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "admin", nil)
	bruno := insertUser(t, pool, ctx, "Bruno Costa", "bruno@example.test", "admin", nil)
	if _, err := pool.Exec(ctx, `UPDATE users SET active = false WHERE id = $1`, bruno); err != nil {
		t.Fatalf("could not deactivate the second admin: %v", err)
	}

	_, err := store.RemoveMember(ctx, pool, ana)
	assertConstraint(t, err, store.ErrConflict, "users_last_admin")
}

func TestRemoveMemberRefusesAnOutsider(t *testing.T) {
	pool, ctx := usersTest(t)

	rui := insertUser(t, pool, ctx, "Rui Costa", "rui@example.test", "outsider", nil)

	_, err := store.RemoveMember(ctx, pool, rui)
	assertConstraint(t, err, store.ErrConflict, "users_not_member")
}

func TestRemoveMemberNotFound(t *testing.T) {
	pool, ctx := usersTest(t)

	const missing = "00000000-0000-7000-8000-000000000000"

	if _, err := store.RemoveMember(ctx, pool, missing); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("error = %v, want store.ErrNotFound", err)
	}
}

func TestRemoveMemberTreatsADeletedAccountAsMissing(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "member", nil)
	if _, err := pool.Exec(ctx, `UPDATE users SET active = false WHERE id = $1`, ana); err != nil {
		t.Fatalf("could not deactivate the account: %v", err)
	}

	if _, err := store.RemoveMember(ctx, pool, ana); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("error = %v, want store.ErrNotFound", err)
	}
}
