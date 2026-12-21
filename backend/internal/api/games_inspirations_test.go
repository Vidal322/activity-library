package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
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
