package store

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"
)

const lockImageQuery = `SELECT pg_advisory_xact_lock(hashtext($1))`

func lockImages(ctx context.Context, tx pgx.Tx, urls ...string) error {
	sorted := slices.DeleteFunc(slices.Clone(urls), func(u string) bool { return u == "" })
	slices.Sort(sorted)

	for _, url := range slices.Compact(sorted) {
		if _, err := tx.Exec(ctx, lockImageQuery, url); err != nil {
			return classify(err)
		}
	}

	return nil
}

func derefImage(image *string) string {
	if image == nil {
		return ""
	}
	return *image
}
