package store

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	lockUsersQuery        = `LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE`
	anyUserQuery          = `SELECT EXISTS (SELECT 1 FROM users)`
	createFirstAdminQuery = `
		INSERT INTO users (name, email, pass_hash, role)
		VALUES ($1, $2, $3, 'admin')
		RETURNING id, name, email, pass_hash, img, role, active, created_at, updated_at`
)

func HasUsers(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	var exists bool
	if err := pool.QueryRow(ctx, anyUserQuery).Scan(&exists); err != nil {
		return false, classify(err)
	}

	return exists, nil
}

func CreateFirstAdmin(ctx context.Context, pool *pgxpool.Pool, name, email, passHash string) (User, bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return User{}, false, classify(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, lockUsersQuery); err != nil {
		return User{}, false, classify(err)
	}

	var exists bool
	if err := tx.QueryRow(ctx, anyUserQuery).Scan(&exists); err != nil {
		return User{}, false, classify(err)
	}
	if exists {
		return User{}, false, nil
	}

	rows, err := tx.Query(ctx, createFirstAdminQuery, name, email, passHash)
	if err != nil {
		return User{}, false, classify(err)
	}

	user, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[User])
	if err != nil {
		return User{}, false, classify(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return User{}, false, classify(err)
	}

	return user, true, nil
}
