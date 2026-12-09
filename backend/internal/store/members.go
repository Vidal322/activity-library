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

const removeMemberQuery = `
	UPDATE users
	SET role = 'outsider'
	WHERE id = $1
	  AND active
	  AND role IN ('member', 'admin')
	RETURNING id, name, email, pass_hash, img, role, active, created_at, updated_at
`

const liveUserExistsQuery = `
	SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND active)
`

const countLiveAdminsQuery = `
	SELECT count(*)
	FROM users
	WHERE role = 'admin'
	  AND active
`

func RemoveMember(ctx context.Context, pool *pgxpool.Pool, userID string) (User, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return User{}, classify(err)
	}
	defer tx.Rollback(ctx)

	locked, err := tx.Exec(ctx, lockLiveAdminsQuery)
	if err != nil {
		return User{}, classify(err)
	}

	rows, err := tx.Query(ctx, removeMemberQuery, userID)
	if err != nil {
		return User{}, classify(err)
	}

	user, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[User])
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, notAMember(ctx, tx, userID)
	}
	if err != nil {
		return User{}, classify(err)
	}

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

	if err := tx.Commit(ctx); err != nil {
		return User{}, classify(err)
	}

	return user, nil
}

func notAMember(ctx context.Context, tx pgx.Tx, userID string) error {
	var exists bool
	if err := tx.QueryRow(ctx, liveUserExistsQuery, userID).Scan(&exists); err != nil {
		return classify(err)
	}
	if !exists {
		return ErrNotFound
	}
	return constraintErr("users_not_member", ErrConflict)
}
