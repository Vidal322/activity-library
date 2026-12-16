package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Vidal322/activity-library/internal/account"
	"github.com/Vidal322/activity-library/internal/auth"
	"github.com/Vidal322/activity-library/internal/config"
	"github.com/Vidal322/activity-library/internal/store"
)

var ErrInvalidAdmin = errors.New("invalid bootstrap admin")

func Run(ctx context.Context, pool *pgxpool.Pool, load func() (config.BootstrapAdmin, error)) (store.User, bool, error) {
	has, err := store.HasUsers(ctx, pool)
	if err != nil {
		return store.User{}, false, fmt.Errorf("check for accounts: %w", err)
	}
	if has {
		return store.User{}, false, nil
	}

	admin, err := load()
	if err != nil {
		return store.User{}, false, fmt.Errorf("load bootstrap admin: %w", err)
	}

	admin.Name = strings.TrimSpace(admin.Name)
	admin.Email = strings.TrimSpace(admin.Email)

	if msg := account.ValidateSignup(admin.Name, admin.Email, admin.Password); msg != "" {
		return store.User{}, false, fmt.Errorf("%w: %s", ErrInvalidAdmin, msg)
	}

	hash, err := auth.Hash(admin.Password)
	if err != nil {
		return store.User{}, false, fmt.Errorf("hash password: %w", err)
	}

	user, created, err := store.CreateFirstAdmin(ctx, pool, admin.Name, admin.Email, hash)
	if err != nil {
		return store.User{}, false, fmt.Errorf("create first admin: %w", err)
	}

	return user, created, nil
}
