package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestHandleGetGameListsVisibleInspirations(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	insertAuthor(t, ctx, pool, testAuthorID)
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	insertGame(t, ctx, pool, testGame{
		ID: testGamePublishedNewer, Title: "Derivado", PublishState: "published",
		MinParticipants: ptr(int32(6)), MaxParticipants: ptr(int32(16)),
		DurationMin: ptr(int32(10)), DurationMax: ptr(int32(15)), CreatedAt: base,
	})
	insertGame(t, ctx, pool, testGame{
		ID: testGamePublishedOlder, Title: "Origem", PublishState: "published",
		MinParticipants: ptr(int32(6)), MaxParticipants: ptr(int32(16)),
		DurationMin: ptr(int32(10)), DurationMax: ptr(int32(15)), CreatedAt: base,
	})
	insertGame(t, ctx, pool, testGame{
		ID: testGameDraft, Title: "Rascunho alheio", PublishState: "draft",
		MinParticipants: ptr(int32(6)), MaxParticipants: ptr(int32(16)),
		DurationMin: ptr(int32(10)), DurationMax: ptr(int32(15)), CreatedAt: base,
	})

	for _, id := range []string{testGamePublishedOlder, testGameDraft} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO game_inspirations (game_id, inspiration_id) VALUES ($1, $2)`,
			testGamePublishedNewer, id); err != nil {
			t.Fatal(err)
		}
	}

	status, raw := getGame(t, srv.URL, testGamePublishedNewer)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, raw)
	}

	var got gameDetail
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("could not decode: %v", err)
	}

	if len(got.Inspirations) != 1 {
		t.Fatalf("inspirations = %+v, want only the published one", got.Inspirations)
	}
	if got.Inspirations[0].ID != testGamePublishedOlder || got.Inspirations[0].Title != "Origem" {
		t.Errorf("inspirations[0] = %+v", got.Inspirations[0])
	}

	_, raw = getGame(t, srv.URL, testGamePublishedOlder)

	var none struct {
		Inspirations json.RawMessage `json:"inspirations"`
	}
	if err := json.Unmarshal(raw, &none); err != nil {
		t.Fatal(err)
	}
	if string(none.Inspirations) != "[]" {
		t.Errorf("inspirations = %s, want []", none.Inspirations)
	}
}

func TestHandleGetGameListsVisibleDerivatives(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	insertAuthor(t, ctx, pool, testAuthorID)
	seedStandaloneGame(t, ctx, pool, testGamePublishedOlder, "Origem", "published")
	seedStandaloneGame(t, ctx, pool, testGamePublishedNewer, "Derivado", "published")
	seedStandaloneGame(t, ctx, pool, testGameDraft, "Rascunho alheio", "draft", testAuthorID)
	insertGame(t, ctx, pool, testGame{
		ID: testGameVariant, Title: "Variação", PublishState: "published",
		OriginalID: ptr(testGamePublishedNewer),
		CreatedAt:  time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
	})
	for _, id := range []string{testGamePublishedNewer, testGameDraft, testGameVariant} {
		linkInspiration(t, ctx, pool, id, testGamePublishedOlder)
	}

	status, raw := getGame(t, srv.URL, testGamePublishedOlder)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, raw)
	}

	var got gameDetail
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Derivatives) != 1 || got.Derivatives[0].ID != testGamePublishedNewer {
		t.Fatalf("derivatives = %+v, want only Derivado", got.Derivatives)
	}

	_, raw = getGame(t, srv.URL, testGamePublishedNewer)

	var none struct {
		Derivatives json.RawMessage `json:"derivatives"`
	}
	if err := json.Unmarshal(raw, &none); err != nil {
		t.Fatal(err)
	}
	if string(none.Derivatives) != "[]" {
		t.Errorf("derivatives = %s, want []", none.Derivatives)
	}
}

func seedStandaloneGame(
	t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	id, title, state string, authors ...string,
) {
	t.Helper()

	insertGame(t, ctx, pool, testGame{
		ID: id, Title: title, PublishState: state, Authors: authors,
		MinParticipants: ptr(int32(6)), MaxParticipants: ptr(int32(16)),
		DurationMin: ptr(int32(10)), DurationMax: ptr(int32(15)),
		CreatedAt: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
	})
}

func linkInspiration(t *testing.T, ctx context.Context, pool *pgxpool.Pool, gameID, inspirationID string) {
	t.Helper()

	if _, err := pool.Exec(ctx,
		`INSERT INTO game_inspirations (game_id, inspiration_id) VALUES ($1, $2)`,
		gameID, inspirationID); err != nil {
		t.Fatal(err)
	}
}

func storedInspirations(t *testing.T, ctx context.Context, pool *pgxpool.Pool, gameID string) []string {
	t.Helper()

	rows, err := pool.Query(ctx, `SELECT inspiration_id::text FROM game_inspirations
		WHERE game_id = $1 ORDER BY inspiration_id`, gameID)
	if err != nil {
		t.Fatal(err)
	}

	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}

	return ids
}

func putInspirations(t *testing.T, baseURL, id, body string) (int, []byte) {
	t.Helper()

	res, err := authedPut(t, baseURL+"/v1/games/"+id+"/inspirations", body)
	if err != nil {
		t.Fatalf("PUT /v1/games/%s/inspirations: %v", id, err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}

	return res.StatusCode, raw
}

func TestHandleEditGameInspirationsReplacesTheSet(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	insertAuthor(t, ctx, pool, testAuthorID)
	seedStandaloneGame(t, ctx, pool, testGamePublishedOlder, "Meu", "draft", testSessionUserID)
	seedStandaloneGame(t, ctx, pool, testGamePublishedNewer, "Antigo", "published")
	seedStandaloneGame(t, ctx, pool, testGamePublishedThird, "Novo", "published")
	linkInspiration(t, ctx, pool, testGamePublishedOlder, testGamePublishedNewer)

	status, raw := putInspirations(t, srv.URL, testGamePublishedOlder,
		`{"inspirations": ["`+testGamePublishedThird+`"]}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, raw)
	}

	var got gameDetail
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Inspirations) != 1 || got.Inspirations[0].ID != testGamePublishedThird {
		t.Errorf("inspirations = %+v, want only Novo", got.Inspirations)
	}

	stored := storedInspirations(t, ctx, pool, testGamePublishedOlder)
	if len(stored) != 1 || stored[0] != testGamePublishedThird {
		t.Errorf("stored = %v, want only Novo", stored)
	}
}

func TestHandleEditGameInspirationsKeepsLinksTheCallerCannotSee(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	insertAuthor(t, ctx, pool, testAuthorID)
	seedStandaloneGame(t, ctx, pool, testGamePublishedOlder, "Partilhado", "published",
		testSessionUserID, testAuthorID)
	seedStandaloneGame(t, ctx, pool, testGameDraft, "Rascunho alheio", "draft", testAuthorID)
	linkInspiration(t, ctx, pool, testGamePublishedOlder, testGameDraft)

	status, raw := putInspirations(t, srv.URL, testGamePublishedOlder, `{"inspirations": []}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, raw)
	}

	stored := storedInspirations(t, ctx, pool, testGamePublishedOlder)
	if len(stored) != 1 || stored[0] != testGameDraft {
		t.Errorf("stored = %v, want the hidden draft kept", stored)
	}
}

func TestHandleEditGameInspirationsRejectsGamesThatCannotInspire(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	insertAuthor(t, ctx, pool, testAuthorID)
	seedStandaloneGame(t, ctx, pool, testGamePublishedOlder, "Meu", "draft", testSessionUserID)
	seedStandaloneGame(t, ctx, pool, testGamePublishedNewer, "Original", "published")
	seedStandaloneGame(t, ctx, pool, testGameDraft, "Rascunho alheio", "draft", testAuthorID)
	insertGame(t, ctx, pool, testGame{
		ID: testGameVariant, Title: "Variação", PublishState: "published",
		OriginalID: ptr(testGamePublishedNewer),
		CreatedAt:  time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
	})

	for name, id := range map[string]string{
		"variation":       testGameVariant,
		"hidden draft":    testGameDraft,
		"unknown":         testGameMissing,
		"the game itself": testGamePublishedOlder,
	} {
		t.Run(name, func(t *testing.T) {
			status, raw := putInspirations(t, srv.URL, testGamePublishedOlder,
				`{"inspirations": ["`+id+`"]}`)
			if status != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422 (body %s)", status, raw)
			}
		})
	}

	if stored := storedInspirations(t, ctx, pool, testGamePublishedOlder); len(stored) != 0 {
		t.Errorf("stored = %v, want none", stored)
	}
}

func TestHandleEditGameInspirationsRejectsANonAuthor(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	insertAuthor(t, ctx, pool, testAuthorID)
	seedStandaloneGame(t, ctx, pool, testGamePublishedNewer, "Alheio", "published", testAuthorID)
	seedStandaloneGame(t, ctx, pool, testGamePublishedOlder, "Outro", "published")

	status, raw := putInspirations(t, srv.URL, testGamePublishedNewer,
		`{"inspirations": ["`+testGamePublishedOlder+`"]}`)
	if status != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %s)", status, raw)
	}
}

func TestHandleEditGameInspirationsRejectsAMissingArray(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	seedStandaloneGame(t, ctx, pool, testGamePublishedOlder, "Meu", "draft", testSessionUserID)

	status, raw := putInspirations(t, srv.URL, testGamePublishedOlder, `{}`)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 (body %s)", status, raw)
	}
}

func TestHandleCreateDraftCreditsTheGameThatInspiredIt(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	insertAuthor(t, ctx, pool, testAuthorID)
	seedStandaloneGame(t, ctx, pool, testGamePublishedOlder, "Origem", "published")

	got := createDraft(t, srv.URL,
		`{"title": "Derivado", "min_participants": 4, "max_participants": 20, "duration_min": 10, "duration_max": 15,
			"inspired_by": "`+testGamePublishedOlder+`"}`)

	if len(got.Inspirations) != 1 || got.Inspirations[0].ID != testGamePublishedOlder {
		t.Errorf("inspirations = %+v, want Origem", got.Inspirations)
	}

	stored := storedInspirations(t, ctx, pool, got.ID)
	if len(stored) != 1 || stored[0] != testGamePublishedOlder {
		t.Errorf("stored = %v, want Origem", stored)
	}
}

func TestHandleCreateDraftRejectsGamesThatCannotInspire(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	insertAuthor(t, ctx, pool, testAuthorID)
	seedStandaloneGame(t, ctx, pool, testGamePublishedNewer, "Original", "published")
	seedStandaloneGame(t, ctx, pool, testGameDraft, "Rascunho alheio", "draft", testAuthorID)
	insertGame(t, ctx, pool, testGame{
		ID: testGameVariant, Title: "Variação", PublishState: "published",
		OriginalID: ptr(testGamePublishedNewer),
		CreatedAt:  time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
	})
	before := countGames(t, ctx, pool)

	for name, id := range map[string]string{
		"variation":    testGameVariant,
		"hidden draft": testGameDraft,
		"unknown":      testGameMissing,
		"malformed":    "nope",
	} {
		t.Run(name, func(t *testing.T) {
			status, raw, _ := postGame(t, srv.URL,
				`{"title": "Derivado", "min_participants": 4, "max_participants": 20, "duration_min": 10, "duration_max": 15,
					"inspired_by": "`+id+`"}`)
			if status != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422 (body %s)", status, raw)
			}
		})
	}

	if after := countGames(t, ctx, pool); after != before {
		t.Errorf("games = %d, want %d", after, before)
	}
}
