package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func seedDeletable(t *testing.T, ctx context.Context, pool *pgxpool.Pool, cover *string) {
	t.Helper()

	insertAuthor(t, ctx, pool, testAuthorID)
	created := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	insertGame(t, ctx, pool, testGame{
		ID: testGamePublishedNewer, Title: "Original", Image: cover,
		MinParticipants: ptr(int32(4)), MaxParticipants: ptr(int32(10)),
		DurationMin: ptr(int32(10)), DurationMax: ptr(int32(20)),
		PublishState: "published", CreatedAt: created,
	})
	insertGame(t, ctx, pool, testGame{
		ID: testGameVariant, Title: "Variation", PublishState: "published",
		OriginalID: ptr(testGamePublishedNewer), CreatedAt: created,
	})
	insertCategory(t, ctx, pool, gameCategory{
		ID: testCategoryIcebreaker, Name: "Icebreaker", Active: true,
		DisplayOrder: 1, FamilyID: testFamilyPurpose, FamilyName: "Purpose",
	}, 1)
	linkGameCategory(t, ctx, pool, testGamePublishedNewer, testCategoryIcebreaker)
	insertBlock(t, ctx, pool, testGamePublishedNewer, gameBlock{
		ID: testBlockSteps, Type: "steps", Content: "Run.", Position: 0,
	})
}

func countRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()

	var n int
	if err := pool.QueryRow(ctx, query, args...).Scan(&n); err != nil {
		t.Fatalf("could not count rows: %v", err)
	}

	return n
}

func TestDeleteGameRequiresAdmin(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	seedDeletable(t, testContext(t), pool, nil)

	status, raw := send(t, http.MethodDelete, srv.URL+"/v1/games/"+testGameVariant, ``, true)
	if status != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 — body %s", status, raw)
	}

	status, _ = send(t, http.MethodDelete, srv.URL+"/v1/games/"+testGameVariant, ``, false)
	if status != http.StatusUnauthorized {
		t.Errorf("anonymous status = %d, want 401", status)
	}

	if n := countRows(t, testContext(t), pool, `SELECT count(*) FROM games`); n != 2 {
		t.Errorf("games left = %d, want 2", n)
	}
}

func TestDeleteGameUnknownIs404(t *testing.T) {
	baseURL, _ := newAdminTestServer(t)

	status, raw := send(t, http.MethodDelete, baseURL+"/v1/games/"+testGameMissing, ``, true)
	if status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 — body %s", status, raw)
	}

	status, _ = send(t, http.MethodDelete, baseURL+"/v1/games/nope", ``, true)
	if status != http.StatusBadRequest {
		t.Errorf("malformed id status = %d, want 400", status)
	}
}

func TestDeleteGameCascadesChildren(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)
	ctx := testContext(t)
	seedDeletable(t, ctx, pool, nil)

	status, raw := send(t, http.MethodDelete, baseURL+"/v1/games/"+testGameVariant, ``, true)
	if status != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 — body %s", status, raw)
	}

	status, raw = send(t, http.MethodDelete,
		baseURL+"/v1/games/"+testGamePublishedNewer, ``, true)
	if status != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 — body %s", status, raw)
	}

	for _, table := range []string{"games", "game_authors", "game_categories", "blocks", "game_search"} {
		if n := countRows(t, ctx, pool, `SELECT count(*) FROM `+table); n != 0 {
			t.Errorf("%s rows left = %d, want 0", table, n)
		}
	}
}

func TestDeleteGameWithVariationsIsRefusedUnlessAsked(t *testing.T) {
	baseURL, pool := newAdminTestServer(t)
	ctx := testContext(t)
	seedDeletable(t, ctx, pool, nil)

	status, raw := send(t, http.MethodDelete,
		baseURL+"/v1/games/"+testGamePublishedNewer, ``, true)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want 409 — body %s", status, raw)
	}
	assertErrorMessage(t, raw, "this game has variations")

	if n := countRows(t, ctx, pool, `SELECT count(*) FROM games`); n != 2 {
		t.Fatalf("games left = %d, want 2", n)
	}

	status, raw = send(t, http.MethodDelete,
		baseURL+"/v1/games/"+testGamePublishedNewer+"?with_variations=true", ``, true)
	if status != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 — body %s", status, raw)
	}

	if n := countRows(t, ctx, pool, `SELECT count(*) FROM games`); n != 0 {
		t.Errorf("games left = %d, want 0", n)
	}
}
