package store_test

import (
	"errors"
	"testing"

	"github.com/Vidal322/activity-library/internal/store"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
)

func assertLastAdminRefused(t *testing.T, err error) {
	t.Helper()

	assertSQLState(t, err, pgerrcode.RestrictViolation)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName != "users_last_admin" {
		t.Errorf("constraint = %q, want %q", pgErr.ConstraintName, "users_last_admin")
	}
}

func TestDatabaseRefusesDemotingTheLastAdmin(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "admin", nil)
	insertUser(t, pool, ctx, "Bruno Reis", "bruno@example.test", "member", nil)

	_, err := pool.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, ana)
	assertLastAdminRefused(t, err)

	got, err := store.GetUserByID(ctx, pool, ana)
	assertRole(t, got, err, "admin")
}

func TestDatabaseRefusesRemovingTheLastAdmin(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "admin", nil)

	_, err := pool.Exec(ctx, `UPDATE users SET role = 'outsider' WHERE id = $1`, ana)
	assertLastAdminRefused(t, err)

	got, err := store.GetUserByID(ctx, pool, ana)
	assertRole(t, got, err, "admin")
}

func TestDatabaseRefusesTheLastAdminDeletingTheirAccount(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "admin", nil)

	_, err := pool.Exec(ctx, `UPDATE users SET active = false WHERE id = $1`, ana)
	assertLastAdminRefused(t, err)

	got, err := store.GetUserByID(ctx, pool, ana)
	assertRole(t, got, err, "admin")
	if !got.Active {
		t.Error("active = false, want true")
	}
}

func TestDatabaseRefusesHardDeletingTheLastAdmin(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "admin", nil)

	_, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, ana)
	assertLastAdminRefused(t, err)
}

func TestDatabaseIgnoresADeletedAdminWhenCounting(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "admin", nil)
	bruno := insertUser(t, pool, ctx, "Bruno Reis", "bruno@example.test", "admin", nil)

	if _, err := pool.Exec(ctx, `UPDATE users SET active = false WHERE id = $1`, bruno); err != nil {
		t.Fatalf("could not deactivate a second admin: %v", err)
	}

	_, err := pool.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, ana)
	assertLastAdminRefused(t, err)
}

func TestDatabaseLetsAnAdminGoWhileAnotherRemains(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "admin", nil)
	bruno := insertUser(t, pool, ctx, "Bruno Reis", "bruno@example.test", "admin", nil)
	carla := insertUser(t, pool, ctx, "Carla Dias", "carla@example.test", "admin", nil)

	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, ana); err != nil {
		t.Fatalf("could not demote an admin while others remain: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET active = false WHERE id = $1`, bruno); err != nil {
		t.Fatalf("could not deactivate an admin while another remains: %v", err)
	}

	got, err := store.GetUserByID(ctx, pool, carla)
	assertRole(t, got, err, "admin")
}

func TestDatabaseLetsTheLastAdminBeEdited(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "admin", nil)

	if _, err := pool.Exec(ctx,
		`UPDATE users SET name = 'Ana M.', role = 'admin', active = true WHERE id = $1`, ana,
	); err != nil {
		t.Fatalf("could not edit the last admin: %v", err)
	}

	got, err := store.GetUserByID(ctx, pool, ana)
	assertRole(t, got, err, "admin")
}

func TestDatabaseLetsAdminsSwapInOneTransaction(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "admin", nil)
	bruno := insertUser(t, pool, ctx, "Bruno Reis", "bruno@example.test", "member", nil)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("could not begin: %v", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, ana); err != nil {
		t.Fatalf("could not demote: %v", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET role = 'admin' WHERE id = $1`, bruno); err != nil {
		t.Fatalf("could not promote: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit refused a swap: %v", err)
	}

	got, err := store.GetUserByID(ctx, pool, bruno)
	assertRole(t, got, err, "admin")
}

func TestDatabaseRefusesTwoTransactionsDemotingTheLastTwoAdmins(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "admin", nil)
	bruno := insertUser(t, pool, ctx, "Bruno Reis", "bruno@example.test", "admin", nil)

	first, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("could not begin the first transaction: %v", err)
	}
	defer first.Rollback(ctx)

	second, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("could not begin the second transaction: %v", err)
	}
	defer second.Rollback(ctx)

	if _, err := first.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, ana); err != nil {
		t.Fatalf("first demotion: %v", err)
	}
	if _, err := second.Exec(ctx, `UPDATE users SET role = 'member' WHERE id = $1`, bruno); err != nil {
		t.Fatalf("second demotion: %v", err)
	}

	if err := first.Commit(ctx); err != nil {
		t.Fatalf("first commit: %v", err)
	}
	assertLastAdminRefused(t, second.Commit(ctx))

	got, err := store.GetUserByID(ctx, pool, bruno)
	assertRole(t, got, err, "admin")
}

func TestDatabaseLeavesAnOrganizationWithoutAdminsAlone(t *testing.T) {
	pool, ctx := usersTest(t)

	ana := insertUser(t, pool, ctx, "Ana Marques", "ana@example.test", "member", nil)
	bruno := insertUser(t, pool, ctx, "Bruno Reis", "bruno@example.test", "member", nil)
	carla := insertUser(t, pool, ctx, "Carla Dias", "carla@example.test", "outsider", nil)

	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'outsider' WHERE id = $1`, ana); err != nil {
		t.Fatalf("could not remove a member: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET active = false WHERE id = $1`, bruno); err != nil {
		t.Fatalf("could not deactivate a member: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, carla); err != nil {
		t.Fatalf("could not delete an outsider: %v", err)
	}
}
