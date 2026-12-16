package api

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"
)

func postDuplicate(t *testing.T, baseURL, id string) (int, []byte, string) {
	t.Helper()

	res, err := authedPost(t, baseURL+"/v1/games/"+id+"/duplicate", "")
	if err != nil {
		t.Fatalf("POST duplicate: %v", err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("could not read the response body: %v", err)
	}

	return res.StatusCode, raw, res.Header.Get("Location")
}

func TestHandleDuplicateGameCopiesEverything(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	insertAuthor(t, ctx, pool, testAuthorID)
	insertCategory(t, ctx, pool, gameCategory{
		ID: testCategoryIcebreaker, Name: "Icebreaker", Active: true,
		FamilyID: testFamilyPurpose, FamilyName: "Purpose",
	}, 1)
	insertLocation(t, ctx, pool, gameLocation{ID: testLocationIndoor, Name: "Indoor"})
	insertMaterial(t, ctx, pool, gameMaterial{ID: testMaterialRope, Name: "Rope"})

	insertGame(t, ctx, pool, testGame{
		ID: testGamePublishedNewer, Title: "Jogo do Lenco", Description: "Two teams",
		Image:           ptr("lenco.png"),
		MinParticipants: ptr(int32(6)), MaxParticipants: ptr(int32(30)),
		DurationMin: ptr(int32(15)), DurationMax: ptr(int32(40)),
		PublishState: "published",
		CreatedAt:    time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
	})
	linkGameCategory(t, ctx, pool, testGamePublishedNewer, testCategoryIcebreaker)
	linkGameLocation(t, ctx, pool, testGamePublishedNewer, testLocationIndoor)
	linkGameMaterial(t, ctx, pool, testGamePublishedNewer, gameMaterial{
		ID: testMaterialRope, QuantityBase: 2, QuantityPerParticipant: 1, Optional: true})
	insertBlock(t, ctx, pool, testGamePublishedNewer,
		gameBlock{ID: testBlockIntro, Type: "paragraph", Content: "Intro", Position: 0})
	insertBlock(t, ctx, pool, testGamePublishedNewer,
		gameBlock{ID: testBlockSteps, Type: "steps", Content: "a\nb", Position: 1})

	status, raw, location := postDuplicate(t, srv.URL, testGamePublishedNewer)
	if status != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %s)", status, raw)
	}

	var got gameDetail
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("could not decode: %v", err)
	}

	if got.ID == testGamePublishedNewer || location != "/v1/games/"+got.ID {
		t.Errorf("id = %s, location = %q", got.ID, location)
	}
	if got.Title != "Jogo do Lenco (cópia)" || got.Description != "Two teams" {
		t.Errorf("title = %q, description = %q", got.Title, got.Description)
	}
	if got.PublishState != "draft" {
		t.Errorf("publish_state = %q, want draft", got.PublishState)
	}
	if got.OriginalID != nil {
		t.Errorf("original_id = %v, want null", *got.OriginalID)
	}
	assertStringPtr(t, "image", got.Image, ptr("lenco.png"))
	assertInt32Ptr(t, "min_participants", got.MinParticipants, ptr(int32(6)))
	assertInt32Ptr(t, "duration_max", got.DurationMax, ptr(int32(40)))

	if len(got.Authors) != 1 || got.Authors[0].ID != testSessionUserID {
		t.Errorf("authors = %v, want only the caller", authorNames(got.Authors))
	}
	if len(got.Categories) != 1 || got.Categories[0].ID != testCategoryIcebreaker {
		t.Errorf("categories = %+v", got.Categories)
	}
	if len(got.Locations) != 1 || got.Locations[0].ID != testLocationIndoor {
		t.Errorf("locations = %+v", got.Locations)
	}
	if len(got.Materials) != 1 || got.Materials[0].ID != testMaterialRope ||
		got.Materials[0].QuantityBase != 2 || got.Materials[0].QuantityPerParticipant != 1 ||
		!got.Materials[0].Optional {
		t.Errorf("materials = %+v", got.Materials)
	}
	if len(got.Blocks) != 2 || got.Blocks[0].Content != "Intro" || got.Blocks[0].Position != 0 ||
		got.Blocks[1].Type != "steps" || got.Blocks[1].ID == testBlockSteps {
		t.Errorf("blocks = %+v", got.Blocks)
	}

	status, raw = getGame(t, srv.URL, testGamePublishedNewer)
	if status != http.StatusOK {
		t.Fatalf("original status = %d (body %s)", status, raw)
	}
	var original gameDetail
	if err := json.Unmarshal(raw, &original); err != nil {
		t.Fatal(err)
	}
	if len(original.Blocks) != 2 || original.Blocks[0].ID != testBlockIntro {
		t.Errorf("the original's blocks changed: %+v", original.Blocks)
	}
}

func TestHandleDuplicateGameOfVariantKeepsResolvedSpine(t *testing.T) {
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
		ID: testGameVariant, Title: "Variant", PublishState: "published",
		OriginalID: ptr(testGamePublishedNewer), CreatedAt: base.Add(time.Hour),
	})

	status, raw, _ := postDuplicate(t, srv.URL, testGameVariant)
	if status != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %s)", status, raw)
	}

	var got gameDetail
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.OriginalID != nil {
		t.Errorf("original_id = %v, want null", *got.OriginalID)
	}
	assertInt32Ptr(t, "min_participants", got.MinParticipants, ptr(int32(6)))
	assertInt32Ptr(t, "duration_min", got.DurationMin, ptr(int32(10)))
}

func TestHandleDuplicateGameNotFound(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)

	insertAuthor(t, ctx, pool, testAuthorID)
	insertGame(t, ctx, pool, testGame{
		ID: testGameDraft, Title: "Someone's draft", PublishState: "draft",
		MinParticipants: ptr(int32(6)), MaxParticipants: ptr(int32(16)),
		DurationMin: ptr(int32(10)), DurationMax: ptr(int32(15)),
		CreatedAt: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
	})

	for name, id := range map[string]string{
		"invisible draft": testGameDraft,
		"unknown":         testGameMissing,
	} {
		t.Run(name, func(t *testing.T) {
			if status, raw, _ := postDuplicate(t, srv.URL, id); status != http.StatusNotFound {
				t.Errorf("status = %d, want 404 (body %s)", status, raw)
			}
		})
	}

	if status, _, _ := postDuplicate(t, srv.URL, "nope"); status != http.StatusBadRequest {
		t.Errorf("malformed id status = %d, want 400", status)
	}
}
