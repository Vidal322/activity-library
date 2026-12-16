package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type User struct {
	ID        string    `db:"id"`
	Name      string    `db:"name"`
	Email     string    `db:"email"`
	PassHash  string    `db:"pass_hash"  json:"-"`
	Img       *string   `db:"img"`
	Role      string    `db:"role"`
	Active    bool      `db:"active"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
}

const getUserByIDQuery = `
	SELECT id, name, email, pass_hash, img, role, active, created_at, updated_at
	FROM users
	WHERE id = $1
`

func GetUserByID(ctx context.Context, pool *pgxpool.Pool, userId string) (User, error) {
	row, err := pool.Query(ctx, getUserByIDQuery, userId)
	if err != nil {
		return User{}, classify(err)
	}

	user, err := pgx.CollectExactlyOneRow(row, pgx.RowToStructByName[User])
	if err != nil {
		return User{}, classify(err)
	}

	return user, nil
}

const getUserByEmailQuery = `
	SELECT id, name, email, pass_hash, img, role, active, created_at, updated_at
	FROM users
	WHERE lower(email) = lower($1) AND active
`

func GetUserByEmail(ctx context.Context, pool *pgxpool.Pool, email string) (User, error) {
	row, err := pool.Query(ctx, getUserByEmailQuery, email)
	if err != nil {
		return User{}, classify(err)
	}

	user, err := pgx.CollectExactlyOneRow(row, pgx.RowToStructByName[User])
	if err != nil {
		return User{}, classify(err)
	}

	return user, nil
}

const createUserQuery = `
      INSERT INTO users (name, email, pass_hash, img)
      VALUES ($1, $2, $3, $4)
      RETURNING id, name, email, pass_hash, img, role, active, created_at, updated_at
`

func CreateUser(
	ctx context.Context,
	pool *pgxpool.Pool,
	name string,
	email string,
	passHash string,
	img *string,
) (User, error) {
	rows, err := pool.Query(ctx, createUserQuery, name, email, passHash, img)
	if err != nil {
		return User{}, classify(err)
	}

	user, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[User])
	if err != nil {
		return User{}, classify(err)
	}

	return user, nil
}

const changePasswordQuery = `
	UPDATE users
	SET pass_hash = $2
	WHERE id = $1
	  AND active
`

func ChangePassword(ctx context.Context, pool *pgxpool.Pool, userID string, passHash string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return classify(err)
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, changePasswordQuery, userID, passHash)
	if err != nil {
		return classify(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	if err := RevokeAllSessionsForUser(ctx, tx, userID); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return classify(err)
	}

	return nil
}

const deleteAccountQuery = `
	UPDATE users
	SET active = false
	WHERE id = $1
	  AND active
	RETURNING role
`

func DeleteAccount(ctx context.Context, pool *pgxpool.Pool, userID string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return classify(err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, lockLiveAdminsQuery); err != nil {
		return classify(err)
	}

	var role string
	if err := tx.QueryRow(ctx, deleteAccountQuery, userID).Scan(&role); err != nil {
		return classify(err)
	}

	if role == "admin" {
		var admins int
		if err := tx.QueryRow(ctx, countLiveAdminsQuery).Scan(&admins); err != nil {
			return classify(err)
		}
		if admins == 0 {
			return constraintErr("users_last_admin", ErrConflict)
		}
	}

	if err := RevokeAllSessionsForUser(ctx, tx, userID); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return classify(err)
	}

	return nil
}
