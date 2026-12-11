package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const lockLiveAdminsQuery = `
	SELECT id
	FROM users
	WHERE role = 'admin'
	  AND active
	FOR UPDATE
`

const changeMemberRoleQuery = `
	UPDATE users
	SET role = $2
	WHERE id = $1
	  AND active
	  AND role IN ('member', 'admin')
	  AND role <> $2
	RETURNING id, name, email, pass_hash, img, role, active, created_at, updated_at
`

const liveUserRoleQuery = `
	SELECT role FROM users WHERE id = $1 AND active
`

const countLiveAdminsQuery = `
	SELECT count(*)
	FROM users
	WHERE role = 'admin'
	  AND active
`

func RemoveMember(ctx context.Context, pool *pgxpool.Pool, userID string) (User, error) {
	return changeMemberRole(ctx, pool, userID, "outsider")
}

func SetMemberRole(ctx context.Context, pool *pgxpool.Pool, userID string, role string) (User, error) {
	if role != "member" && role != "admin" {
		return User{}, constraintErr("users_member_role", ErrInvalid)
	}
	return changeMemberRole(ctx, pool, userID, role)
}

func changeMemberRole(ctx context.Context, pool *pgxpool.Pool, userID string, role string) (User, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return User{}, classify(err)
	}
	defer tx.Rollback(ctx)

	locked, err := tx.Exec(ctx, lockLiveAdminsQuery)
	if err != nil {
		return User{}, classify(err)
	}

	rows, err := tx.Query(ctx, changeMemberRoleQuery, userID, role)
	if err != nil {
		return User{}, classify(err)
	}

	user, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[User])
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, explainUnchangedRole(ctx, tx, userID)
	}
	if err != nil {
		return User{}, classify(err)
	}

	if role != "admin" {
		var admins int
		if err := tx.QueryRow(ctx, countLiveAdminsQuery).Scan(&admins); err != nil {
			return User{}, classify(err)
		}
		if locked.RowsAffected() > 0 && admins == 0 {
			return User{}, constraintErr("users_last_admin", ErrConflict)
		}

		if err := RevokeAllSessionsForUser(ctx, tx, userID); err != nil {
			return User{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return User{}, classify(err)
	}

	return user, nil
}

func explainUnchangedRole(ctx context.Context, tx pgx.Tx, userID string) error {
	var current string
	if err := tx.QueryRow(ctx, liveUserRoleQuery, userID).Scan(&current); err != nil {
		return classify(err)
	}
	if current == "outsider" {
		return constraintErr("users_not_member", ErrConflict)
	}
	return constraintErr("users_role_unchanged", ErrConflict)
}

const listMembersQuery = `
	SELECT id, name, email, pass_hash, img, role, active, created_at, updated_at
	FROM users
	WHERE active
	  AND role IN ('member', 'admin')
	ORDER BY lower(name), id
`

func ListMembers(ctx context.Context, pool *pgxpool.Pool) ([]User, error) {
	rows, err := pool.Query(ctx, listMembersQuery)
	if err != nil {
		return nil, classify(err)
	}

	members, err := pgx.CollectRows(rows, pgx.RowToStructByName[User])
	if err != nil {
		return nil, classify(err)
	}

	return members, nil
}
