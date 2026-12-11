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

func TestSetMemberRolePromotesWithoutRevoking(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "member", nil)
	newSession(t, pool, ctx, ana, "hash-ana")

	promoted, err := store.SetMemberRole(ctx, pool, ana, "admin")
	assertRole(t, promoted, err, "admin")

	if _, err := store.GetSession(ctx, pool, "hash-ana"); err != nil {
		t.Errorf("promotion revoked the session: %v", err)
	}
}

func TestSetMemberRoleDemotesAndRevokes(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "admin", nil)
	bruno := insertUser(t, pool, ctx, "Bruno Costa", "bruno@example.test", "admin", nil)
	newSession(t, pool, ctx, ana, "hash-ana")
	newSession(t, pool, ctx, bruno, "hash-bruno")

	demoted, err := store.SetMemberRole(ctx, pool, ana, "member")
	assertRole(t, demoted, err, "member")

	if _, err := store.GetSession(ctx, pool, "hash-ana"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("error = %v, want store.ErrNotFound for the demoted admin's session", err)
	}
	if _, err := store.GetSession(ctx, pool, "hash-bruno"); err != nil {
		t.Errorf("an unrelated session was revoked: %v", err)
	}
}

func TestSetMemberRoleRefusesDemotingTheLastAdmin(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "admin", nil)
	newSession(t, pool, ctx, ana, "hash-ana")

	_, err := store.SetMemberRole(ctx, pool, ana, "member")
	assertConstraint(t, err, store.ErrConflict, "users_last_admin")

	stored, err := store.GetUserByID(ctx, pool, ana)
	assertRole(t, stored, err, "admin")
	if _, err := store.GetSession(ctx, pool, "hash-ana"); err != nil {
		t.Errorf("the refused demotion still revoked the session: %v", err)
	}
}

func TestSetMemberRoleRefusesAnUnchangedRole(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "member", nil)
	bruno := insertUser(t, pool, ctx, "Bruno Costa", "bruno@example.test", "admin", nil)

	_, err := store.SetMemberRole(ctx, pool, ana, "member")
	assertConstraint(t, err, store.ErrConflict, "users_role_unchanged")

	_, err = store.SetMemberRole(ctx, pool, bruno, "admin")
	assertConstraint(t, err, store.ErrConflict, "users_role_unchanged")
}

func TestSetMemberRoleRefusesAnOutsider(t *testing.T) {
	pool, ctx := usersTest(t)

	rui := insertUser(t, pool, ctx, "Rui Costa", "rui@example.test", "outsider", nil)

	_, err := store.SetMemberRole(ctx, pool, rui, "admin")
	assertConstraint(t, err, store.ErrConflict, "users_not_member")

	stored, err := store.GetUserByID(ctx, pool, rui)
	assertRole(t, stored, err, "outsider")
}

func TestSetMemberRoleRefusesOtherRoles(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "member", nil)
	insertUser(t, pool, ctx, "Bruno Costa", "bruno@example.test", "admin", nil)
	newSession(t, pool, ctx, ana, "hash-ana")

	for _, role := range []string{"outsider", "owner", ""} {
		_, err := store.SetMemberRole(ctx, pool, ana, role)
		assertConstraint(t, err, store.ErrInvalid, "users_member_role")
	}

	stored, err := store.GetUserByID(ctx, pool, ana)
	assertRole(t, stored, err, "member")
	if _, err := store.GetSession(ctx, pool, "hash-ana"); err != nil {
		t.Errorf("a refused role revoked the session: %v", err)
	}
}

func TestSetMemberRoleNotFound(t *testing.T) {
	pool, ctx := usersTest(t)

	const missing = "00000000-0000-7000-8000-000000000000"

	if _, err := store.SetMemberRole(ctx, pool, missing, "admin"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("error = %v, want store.ErrNotFound", err)
	}
}

func TestListMembersReturnsLiveMembersAndAdminsByName(t *testing.T) {
	pool, ctx := usersTest(t)

	ze := insertUser(t, pool, ctx, "Zé Lopes", "ze@example.test", "member", nil)
	ana := insertUser(t, pool, ctx, "ana Marques", "ana@example.test", "admin", nil)
	bruno := insertUser(t, pool, ctx, "Bruno Costa", "bruno@example.test", "member", nil)
	insertUser(t, pool, ctx, "Rui Costa", "rui@example.test", "outsider", nil)
	gone := insertUser(t, pool, ctx, "Carla Dias", "carla@example.test", "member", nil)
	if _, err := pool.Exec(ctx, `UPDATE users SET active = false WHERE id = $1`, gone); err != nil {
		t.Fatalf("could not deactivate the account: %v", err)
	}

	members, err := store.ListMembers(ctx, pool)
	if err != nil {
		t.Fatalf("could not list the members: %v", err)
	}

	want := []string{ana, bruno, ze}
	if len(members) != len(want) {
		t.Fatalf("got %d members (%+v), want %d", len(members), members, len(want))
	}
	for i, id := range want {
		if members[i].ID != id {
			t.Errorf("members[%d] = %s (%s), want %s", i, members[i].ID, members[i].Name, id)
		}
	}
	if members[0].Email != "ana@example.test" || members[0].Role != "admin" {
		t.Errorf("first member = %+v, want Ana's email and admin role", members[0])
	}
}

func TestListMembersIsEmptyNotNil(t *testing.T) {
	pool, ctx := usersTest(t)

	insertUser(t, pool, ctx, "Rui Costa", "rui@example.test", "outsider", nil)

	members, err := store.ListMembers(ctx, pool)
	if err != nil {
		t.Fatalf("could not list the members: %v", err)
	}
	if members == nil || len(members) != 0 {
		t.Errorf("members = %#v, want an empty slice", members)
	}
}
