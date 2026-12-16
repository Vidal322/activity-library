package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestHandleGamesListCarriesCategories(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	insertAuthor(t, ctx, pool, testAuthorID)
	insertCategory(t, ctx, pool, gameCategory{
		ID: testCategoryIcebreaker, Name: "Icebreaker", Active: true,
		FamilyID: testFamilyPurpose, FamilyName: "Purpose",
	}, 1)

	insertGame(t, ctx, pool, testGame{
		ID: testGamePublishedNewer, Title: "With", PublishState: "published",
		MinParticipants: ptr(int32(4)), MaxParticipants: ptr(int32(12)),
		DurationMin: ptr(int32(10)), DurationMax: ptr(int32(20)),
		CreatedAt: time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC),
	})
	insertGame(t, ctx, pool, testGame{
		ID: testGamePublishedOlder, Title: "Without", PublishState: "published",
		MinParticipants: ptr(int32(4)), MaxParticipants: ptr(int32(12)),
		DurationMin: ptr(int32(10)), DurationMax: ptr(int32(20)),
		CreatedAt: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
	})
	linkGameCategory(t, ctx, pool, testGamePublishedNewer, testCategoryIcebreaker)

	body := getGames(t, srv.URL)
	assertGameIDs(t, body, testGamePublishedNewer, testGamePublishedOlder)

	got := body.Games[0].Categories
	if len(got) != 1 || got[0].ID != testCategoryIcebreaker || got[0].Name != "Icebreaker" ||
		got[0].FamilyID != testFamilyPurpose || got[0].FamilyName != "Purpose" {
		t.Errorf("categories = %+v, want the one linked category with its family", got)
	}

	if body.Games[1].Categories == nil || len(body.Games[1].Categories) != 0 {
		t.Errorf("categories = %v, want an empty array", body.Games[1].Categories)
	}
}

func TestHandleGamesListWithCategoriesOnSearch(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	insertAuthor(t, ctx, pool, testAuthorID)
	insertCategory(t, ctx, pool, gameCategory{
		ID: testCategoryIcebreaker, Name: "Icebreaker", Active: true,
		FamilyID: testFamilyPurpose, FamilyName: "Purpose",
	}, 1)
	insertGame(t, ctx, pool, testGame{
		ID: testGamePublishedNewer, Title: "Corrida de sacos", PublishState: "published",
		MinParticipants: ptr(int32(4)), MaxParticipants: ptr(int32(12)),
		DurationMin: ptr(int32(10)), DurationMax: ptr(int32(20)),
		CreatedAt: time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC),
	})
	linkGameCategory(t, ctx, pool, testGamePublishedNewer, testCategoryIcebreaker)

	body := getGamesFiltered(t, srv.URL, "query=sacos")
	assertGameIDs(t, body, testGamePublishedNewer)

	if len(body.Games[0].Categories) != 1 {
		t.Errorf("categories = %v, want one", body.Games[0].Categories)
	}
}

func TestHandleGetGameListsVisibleVariations(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	insertAuthor(t, ctx, pool, testAuthorID)
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	insertGame(t, ctx, pool, testGame{
		ID: testGamePublishedNewer, Title: "Original", PublishState: "published",
		MinParticipants: ptr(int32(6)), MaxParticipants: ptr(int32(16)),
		DurationMin: ptr(int32(10)), DurationMax: ptr(int32(15)), CreatedAt: base,
	})
	insertGame(t, ctx, pool, testGame{
		ID: testGameVariant, Title: "Public variation", PublishState: "published",
		OriginalID: ptr(testGamePublishedNewer), NoMaterials: true,
		CreatedAt: base.Add(time.Hour),
	})
	insertGame(t, ctx, pool, testGame{
		ID: testGameVariantShort, Title: "Someone else's draft", PublishState: "draft",
		OriginalID: ptr(testGamePublishedNewer), CreatedAt: base.Add(2 * time.Hour),
	})
	insertGame(t, ctx, pool, testGame{
		ID: testGamePublishedThird, Title: "My draft", PublishState: "draft",
		OriginalID: ptr(testGamePublishedNewer), CreatedAt: base.Add(3 * time.Hour),
		Authors: []string{testSessionUserID},
	})

	status, raw := getGame(t, srv.URL, testGamePublishedNewer)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, raw)
	}

	var got gameDetail
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("could not decode: %v", err)
	}

	if len(got.Variations) != 2 {
		t.Fatalf("variations = %+v, want the public one and my draft", got.Variations)
	}

	v := got.Variations[0]
	if v.ID != testGameVariant || v.Title != "Public variation" || !v.NoMaterials ||
		v.PublishState != "published" {
		t.Errorf("variations[0] = %+v", v)
	}
	if v.MinParticipants == nil || *v.MinParticipants != 6 {
		t.Errorf("min_participants = %v, want 6 inherited from the original", v.MinParticipants)
	}
	if got.Variations[1].ID != testGamePublishedThird || got.Variations[1].PublishState != "draft" {
		t.Errorf("variations[1] = %+v", got.Variations[1])
	}
	if got.VariationCount != 2 {
		t.Errorf("variation_count = %d, want 2", got.VariationCount)
	}
}

func TestHandleGetGameVariationsEmptyArray(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	insertAuthor(t, ctx, pool, testAuthorID)
	insertGame(t, ctx, pool, testGame{
		ID: testGamePublishedNewer, Title: "Alone", PublishState: "published",
		MinParticipants: ptr(int32(6)), MaxParticipants: ptr(int32(16)),
		DurationMin: ptr(int32(10)), DurationMax: ptr(int32(15)),
		CreatedAt: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
	})

	_, raw := getGame(t, srv.URL, testGamePublishedNewer)

	var got struct {
		Variations json.RawMessage `json:"variations"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if string(got.Variations) != "[]" {
		t.Errorf("variations = %s, want []", got.Variations)
	}
}
