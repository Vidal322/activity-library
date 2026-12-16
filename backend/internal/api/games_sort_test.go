package api

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Vidal322/activity-library/internal/testutil"
)

const (
	sortGameZebra           = "60000000-0000-7000-8000-0000000000b1"
	sortGameArvore          = "60000000-0000-7000-8000-0000000000b2"
	sortGameBalao           = "60000000-0000-7000-8000-0000000000b3"
	sortGameVariant         = "60000000-0000-7000-8000-0000000000b4"
	sortGameAbelha          = "60000000-0000-7000-8000-0000000000b5"
	sortGameDraft           = "60000000-0000-7000-8000-0000000000b6"
	sortGameNoDurationLow   = "60000000-0000-7000-8000-0000000000b7"
	sortGameNoDurationHigh  = "60000000-0000-7000-8000-0000000000b8"
	sortNoDurationHighTitle = "Sem Duracao Alta"
	sortNoDurationLowTitle  = "Sem Duracao Baixa"
)

var (
	sortNewestOrder = []string{
		sortGameAbelha, sortGameVariant, sortGameBalao, sortGameArvore, sortGameZebra,
	}
	sortTitleOrder = []string{
		sortGameAbelha, sortGameArvore, sortGameBalao, sortGameVariant, sortGameZebra,
	}
	sortDurationOrder = []string{
		sortGameArvore, sortGameAbelha, sortGameBalao, sortGameVariant, sortGameZebra,
	}
	sortKinds = []string{"newest", "title", "duration"}
)

func seedSortFixture(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()

	insertAuthor(t, ctx, pool, testAuthorID)

	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	games := []testGame{
		{
			ID: sortGameZebra, Title: "Zebra Run", PublishState: "published",
			DurationMin: ptr(int32(40)), DurationMax: ptr(int32(50)), CreatedAt: base,
		},
		{
			ID: sortGameArvore, Title: "Árvore Viva", PublishState: "published",
			DurationMin: ptr(int32(5)), DurationMax: ptr(int32(8)),
			CreatedAt: base.Add(time.Hour),
		},
		{
			ID: sortGameBalao, Title: "Balão", PublishState: "published",
			DurationMin: ptr(int32(25)), DurationMax: ptr(int32(30)),
			CreatedAt: base.Add(2 * time.Hour),
		},
		{
			ID: sortGameVariant, Title: "Corrida Gigante", PublishState: "published",
			OriginalID: ptr(sortGameBalao), CreatedAt: base.Add(3 * time.Hour),
		},
		{
			ID: sortGameAbelha, Title: "abelha rainha", PublishState: "published",
			DurationMin: ptr(int32(10)), DurationMax: ptr(int32(15)),
			CreatedAt: base.Add(4 * time.Hour),
		},
		{
			ID: sortGameDraft, Title: "Abacate", PublishState: "draft",
			DurationMin: ptr(int32(1)), DurationMax: ptr(int32(2)),
			CreatedAt: base.Add(5 * time.Hour),
		},
	}

	for _, g := range games {
		if g.OriginalID == nil {
			g.MinParticipants = ptr(int32(4))
			g.MaxParticipants = ptr(int32(12))
		}
		insertGame(t, ctx, pool, g)
	}
}

func allowGamesWithoutDuration(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	ctx := testContext(t)
	if _, err := pool.Exec(ctx, `ALTER TABLE games DROP CONSTRAINT games_non_variant_complete`); err != nil {
		t.Fatalf("could not drop games_non_variant_complete: %v", err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
		defer cancel()

		testutil.Truncate(t, pool)

		_, err := pool.Exec(ctx, `
			ALTER TABLE games ADD CONSTRAINT games_non_variant_complete CHECK (
				original_id IS NOT NULL
				OR (min_participants IS NOT NULL
					AND max_participants IS NOT NULL
					AND duration_min IS NOT NULL
					AND duration_max IS NOT NULL))`)
		if err != nil {
			t.Errorf("could not restore games_non_variant_complete: %v", err)
		}
	})
}

func sortOrderFor(sort string) []string {
	switch sort {
	case "title":
		return sortTitleOrder
	case "duration":
		return sortDurationOrder
	}
	return sortNewestOrder
}

func assertIDs(t *testing.T, got []string, want ...string) {
	t.Helper()

	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("ids = %v, want %v", got, want)
	}
}

func TestHandleGamesListSortsNewestByDefault(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	seedSortFixture(t, testContext(t), pool)

	for _, query := range []string{"", "sort=newest"} {
		assertGameIDs(t, getGamesFiltered(t, srv.URL, query), sortNewestOrder...)
	}
}

func TestHandleGamesListSortsByTitleWithPortugueseCollation(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	seedSortFixture(t, testContext(t), pool)

	assertGameIDs(t, getGamesFiltered(t, srv.URL, "sort=title"), sortTitleOrder...)
}

func TestHandleGamesListSortsByDurationShortestFirst(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	seedSortFixture(t, testContext(t), pool)

	assertGameIDs(t, getGamesFiltered(t, srv.URL, "sort=duration"), sortDurationOrder...)
}

func TestHandleGamesListSortsVariantByInheritedDuration(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	seedSortFixture(t, testContext(t), pool)

	body := getGamesFiltered(t, srv.URL, "sort=duration")
	assertGameIDs(t, body, sortDurationOrder...)

	for i, g := range body.Games {
		if g.ID != sortGameVariant {
			continue
		}
		if g.DurationMin == nil || *g.DurationMin != 25 {
			t.Errorf("variant duration_min = %v, want 25", g.DurationMin)
		}
		if i != 3 {
			t.Errorf("variant sits at %d, want between Balão and Zebra Run", i)
		}
	}
}

func TestHandleGamesListSortsTitleTiesByID(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)
	insertAuthor(t, ctx, pool, testAuthorID)

	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	for i, id := range []string{testGamePublishedThird, testGamePublishedNewer, testGamePublishedOlder} {
		insertGame(t, ctx, pool, testGame{
			ID: id, Title: "Mesmo Nome", PublishState: "published",
			MinParticipants: ptr(int32(4)), MaxParticipants: ptr(int32(12)),
			DurationMin: ptr(int32(10)), DurationMax: ptr(int32(20)),
			CreatedAt: base.Add(time.Duration(i) * time.Hour),
		})
	}

	want := []string{testGamePublishedNewer, testGamePublishedOlder, testGamePublishedThird}

	assertGameIDs(t, getGamesFiltered(t, srv.URL, "sort=title"), want...)
	assertIDs(t, pageGames(t, srv.URL, "sort=title", 1), want...)
}

func TestHandleGamesListSortByDurationPutsMissingDurationsLast(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	ctx := testContext(t)
	seedSortFixture(t, ctx, pool)
	allowGamesWithoutDuration(t, pool)

	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	insertGame(t, ctx, pool, testGame{
		ID: sortGameNoDurationHigh, Title: sortNoDurationHighTitle, PublishState: "published",
		MinParticipants: ptr(int32(4)), MaxParticipants: ptr(int32(12)),
		CreatedAt: base.Add(6 * time.Hour),
	})
	insertGame(t, ctx, pool, testGame{
		ID: sortGameNoDurationLow, Title: sortNoDurationLowTitle, PublishState: "published",
		MinParticipants: ptr(int32(4)), MaxParticipants: ptr(int32(12)),
		CreatedAt: base.Add(7 * time.Hour),
	})

	want := append(append([]string{}, sortDurationOrder...),
		sortGameNoDurationLow, sortGameNoDurationHigh)

	assertGameIDs(t, getGamesFiltered(t, srv.URL, "sort=duration"), want...)
	assertIDs(t, pageGames(t, srv.URL, "sort=duration", 1), want...)

	wantTitle := []string{
		sortGameAbelha, sortGameArvore, sortGameBalao, sortGameVariant,
		sortGameNoDurationHigh, sortGameNoDurationLow, sortGameZebra,
	}
	assertGameIDs(t, getGamesFiltered(t, srv.URL, "sort=title"), wantTitle...)
}

func TestHandleGamesListSortPagesThroughEveryGameExactlyOnce(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	seedSortFixture(t, testContext(t), pool)

	for _, sort := range sortKinds {
		for _, limit := range []int{1, 2, 3, 50} {
			t.Run(sort+"/limit"+strconv.Itoa(limit), func(t *testing.T) {
				assertIDs(t, pageGames(t, srv.URL, "sort="+sort, limit), sortOrderFor(sort)...)
			})
		}
	}
}

func TestHandleGamesListSortComposesWithFilters(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	seedFilterFixture(t, testContext(t), pool)

	cases := map[string][]string{
		"category=" + testCategoryIcebreaker + "&sort=title": {
			testGamePublishedOlder, testGamePublishedNewer,
		},
		"location=" + testLocationIndoor + "&sort=title": {
			testGamePublishedThird, testGamePublishedNewer,
		},
		"participants=8&sort=title": {
			testGamePublishedThird, testGamePublishedOlder, testGamePublishedNewer,
		},
		"duration=15&sort=duration": {
			testGamePublishedNewer, testGamePublishedOlder, testGamePublishedThird,
		},
	}

	for query, want := range cases {
		t.Run(query, func(t *testing.T) {
			assertGameIDs(t, getGamesFiltered(t, srv.URL, query), want...)
			assertIDs(t, pageGames(t, srv.URL, query, 1), want...)
		})
	}
}

func TestHandleGamesListSortRejectsCursorFromAnotherSort(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	seedSortFixture(t, testContext(t), pool)

	for _, from := range sortKinds {
		for _, to := range sortKinds {
			if from == to {
				continue
			}

			t.Run(from+" under "+to, func(t *testing.T) {
				body := getGamesFiltered(t, srv.URL, "limit=1&sort="+from)
				if body.NextCursor == nil {
					t.Fatal("the first page carried no cursor")
				}

				status, _, raw := getGamesRaw(t, srv.URL,
					"cursor="+url.QueryEscape(*body.NextCursor)+"&sort="+to)
				if status != http.StatusBadRequest {
					t.Fatalf("status = %d, want %d (body %s)", status, http.StatusBadRequest, raw)
				}
				assertErrorMessage(t, raw, "cursor: was issued for sort "+from+", not "+to)
			})
		}
	}

	t.Run("default list cursor under title", func(t *testing.T) {
		body := getGamesFiltered(t, srv.URL, "limit=1")
		if body.NextCursor == nil {
			t.Fatal("the first page carried no cursor")
		}

		status, _, raw := getGamesRaw(t, srv.URL,
			"cursor="+url.QueryEscape(*body.NextCursor)+"&sort=title")
		if status != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d (body %s)", status, http.StatusBadRequest, raw)
		}
		assertErrorMessage(t, raw, "cursor: was issued for sort newest, not title")
	})
}

func TestHandleGamesListRejectsMalformedSort(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	seedSortFixture(t, testContext(t), pool)

	const oneOf = " is not one of newest, title, duration"

	for query, want := range map[string]string{
		"sort=popular":             `sort: "popular"` + oneOf,
		"sort=":                    `sort: ""` + oneOf,
		"sort=Title":               `sort: "Title"` + oneOf,
		"sort=title&sort=title":    "sort: expects a single value",
		"sort=title&sort=duration": "sort: expects a single value",
		"query=balão&sort=rank":    `sort: "rank"` + oneOf,
	} {
		t.Run(query, func(t *testing.T) {
			status, _, raw := getGamesRaw(t, srv.URL, query)
			if status != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d (body %s)", status, http.StatusBadRequest, raw)
			}
			assertErrorMessage(t, raw, want)
		})
	}
}

func searchOrderFor(sort string) []string {
	switch sort {
	case "title":
		return []string{testGamePublishedOlder, testGamePublishedThird, testGamePublishedNewer}
	case "duration":
		return []string{testGamePublishedNewer, testGamePublishedOlder, testGamePublishedThird}
	}
	return []string{testGamePublishedNewer, testGamePublishedThird, testGamePublishedOlder}
}

func TestHandleGamesListSearchWithoutSortKeepsRelevance(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	seedSearchFixture(t, testContext(t), pool)

	want := []string{testGamePublishedNewer, testGamePublishedThird, testGamePublishedOlder}

	assertGameIDs(t, getGamesFiltered(t, srv.URL, "query=balão"), want...)
	assertIDs(t, pageGames(t, srv.URL, "query=balão", 1), want...)

	first := getGamesFiltered(t, srv.URL, "query=balão&limit=1")
	if first.NextCursor == nil {
		t.Fatal("the first page carried no cursor")
	}

	decoded, err := base64.RawURLEncoding.DecodeString(*first.NextCursor)
	if err != nil {
		t.Fatalf("could not decode the cursor: %v", err)
	}
	if !strings.HasPrefix(string(decoded), "o|") {
		t.Errorf("cursor = %q, want an offset cursor", decoded)
	}
}

func TestHandleGamesListSearchWithSortOrdersMatchesByKey(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	seedSearchFixture(t, testContext(t), pool)

	for _, sort := range sortKinds {
		assertGameIDs(t, getGamesFiltered(t, srv.URL, "query=balão&sort="+sort),
			searchOrderFor(sort)...)
	}
}

func TestHandleGamesListSearchWithSortPagesEveryMatchOnce(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	seedSearchFixture(t, testContext(t), pool)

	for _, sort := range sortKinds {
		for _, limit := range []int{1, 2} {
			t.Run(sort+"/limit"+strconv.Itoa(limit), func(t *testing.T) {
				assertIDs(t,
					pageGames(t, srv.URL, "query=balão&sort="+sort, limit),
					searchOrderFor(sort)...)
			})
		}
	}
}

func TestHandleGamesListSearchWithSortComposesWithFilters(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	seedSearchFixture(t, testContext(t), pool)

	assertGameIDs(t,
		getGamesFiltered(t, srv.URL, "query=balão&sort=title&category="+testCategoryActive),
		testGamePublishedOlder, testGamePublishedNewer)
}

func TestHandleGamesListSearchSortCursorsDoNotCross(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	seedSearchFixture(t, testContext(t), pool)

	const want = "cursor: is not a cursor this endpoint issued"

	t.Run("offset cursor under a sort", func(t *testing.T) {
		body := getGamesFiltered(t, srv.URL, "query=balão&limit=1")
		if body.NextCursor == nil {
			t.Fatal("the first page carried no cursor")
		}

		status, _, raw := getGamesRaw(t, srv.URL,
			"cursor="+url.QueryEscape(*body.NextCursor)+"&query=balão&sort=title")
		if status != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d (body %s)", status, http.StatusBadRequest, raw)
		}
		assertErrorMessage(t, raw, want)
	})

	t.Run("keyset cursor under relevance", func(t *testing.T) {
		body := getGamesFiltered(t, srv.URL, "query=balão&sort=title&limit=1")
		if body.NextCursor == nil {
			t.Fatal("the first page carried no cursor")
		}

		status, _, raw := getGamesRaw(t, srv.URL,
			"cursor="+url.QueryEscape(*body.NextCursor)+"&query=balão")
		if status != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d (body %s)", status, http.StatusBadRequest, raw)
		}
		assertErrorMessage(t, raw, want)
	})
}

func TestHandleGamesListSearchWithSortMatchesNothing(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	seedSearchFixture(t, testContext(t), pool)

	body := getGamesFiltered(t, srv.URL, "query=trampolim&sort=title")

	assertGameIDs(t, body)
	if body.NextCursor != nil {
		t.Errorf("next_cursor = %q, want null", *body.NextCursor)
	}
}
