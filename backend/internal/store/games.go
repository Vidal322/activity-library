package store

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Vidal322/activity-library/internal/optional"
)

type Game struct {
	ID              string  `db:"id"`
	Title           string  `db:"title"`
	Description     string  `db:"description"`
	Image           *string `db:"image"`
	MinParticipants *int32  `db:"min_participants"`
	MaxParticipants *int32  `db:"max_participants"`
	DurationMin     *int32  `db:"duration_min"`
	DurationMax     *int32  `db:"duration_max"`
	NoMaterials     bool    `db:"no_materials"`

	// PublishState is 'draft' or 'published'. It rides along with the card
	// because a draft only ever reaches its own author, who has to be able to
	// tell it apart from work they have already published.
	PublishState string `db:"publish_state"`

	OriginalID *string `db:"original_id"`

	VariationCount int32 `db:"variation_count"`

	OwnMinParticipants *int32 `db:"own_min_participants"`
	OwnMaxParticipants *int32 `db:"own_max_participants"`
	OwnDurationMin     *int32 `db:"own_duration_min"`
	OwnDurationMax     *int32 `db:"own_duration_max"`

	// CreatedAt is the first half of the list's sort key, and so of the
	// cursor. It is not part of the card the client renders.
	CreatedAt time.Time `db:"created_at"`
	// Field not in db, the tag warns pgx about it
	Authors    []GameAuthor   `db:"-"`
	Categories []GameCategory `db:"-"`
}

type GameAuthor struct {
	ID   string  `db:"id"`
	Name string  `db:"name"`
	Img  *string `db:"img"`
}

type GameSort string

const (
	SortNewest   GameSort = "newest"
	SortTitle    GameSort = "title"
	SortDuration GameSort = "duration"
)

type GameFilter struct {
	CategoryIDs  []string
	LocationIDs  []string
	Participants *int32
	Duration     *int32
	NoMaterials  *bool
}

// gameColumns reads the spine resolved in s, and keeps the game's own values
// beside it under own_*. It names s, so every query that selects it reads FROM
// gameSource.
const gameColumns = `
	SELECT g.id, g.title, g.description, g.image,
	       s.min_participants, s.max_participants,
	       s.duration_min, s.duration_max,
	       g.no_materials, g.publish_state, g.original_id, g.created_at,
	       (SELECT count(*)::int FROM games v
	        WHERE v.original_id = g.id
	          AND (v.publish_state = 'published' OR EXISTS (
	                SELECT 1 FROM game_authors vga
	                WHERE vga.game_id = v.id AND vga.user_id = @viewer_id::uuid)))
	           AS variation_count,
	       g.min_participants AS own_min_participants,
	       g.max_participants AS own_max_participants,
	       g.duration_min AS own_duration_min,
	       g.duration_max AS own_duration_max`

const gameSource = `
	FROM games g
	LEFT JOIN games o ON o.id = g.original_id
	CROSS JOIN LATERAL (
	    SELECT coalesce(g.min_participants, o.min_participants) AS min_participants,
	           coalesce(g.max_participants, o.max_participants) AS max_participants,
	           coalesce(g.duration_min, o.duration_min) AS duration_min,
	           coalesce(g.duration_max, o.duration_max) AS duration_max
	) s`

const gameFilters = `
	  AND g.original_id IS NULL
	  AND (
	        SELECT count(*) FROM game_categories gc
	        WHERE gc.game_id = g.id AND gc.category_id = ANY(@category_ids::uuid[])
	      ) = coalesce(cardinality(@category_ids::uuid[]), 0)
	  AND (
	        SELECT count(*) FROM game_locations gl
	        WHERE gl.game_id = g.id AND gl.location_id = ANY(@location_ids::uuid[])
	      ) = coalesce(cardinality(@location_ids::uuid[]), 0)
	  AND (@participants::int IS NULL OR (
	            s.min_participants <= @participants
	        AND s.max_participants >= @participants))
	  AND (@duration::int IS NULL OR (
	            s.duration_min <= @duration
	        AND s.duration_max >= @duration))
	  AND (@no_materials::bool IS NULL OR g.no_materials = @no_materials)`

func (f GameFilter) namedArgs() pgx.StrictNamedArgs {
	return pgx.StrictNamedArgs{
		"category_ids": f.CategoryIDs,
		"location_ids": f.LocationIDs,
		"participants": f.Participants,
		"duration":     f.Duration,
		"no_materials": f.NoMaterials,
	}
}

const gameAuthorship = `EXISTS (
	         SELECT 1 FROM game_authors ga
	         WHERE ga.game_id = g.id AND ga.user_id = @viewer_id::uuid)`

const gameVisibility = `
	  (g.publish_state = 'published'
	   OR ` + gameAuthorship + `)`

const gameSearchMatch = `
	  AND (@q::text IS NULL OR EXISTS (
	        SELECT 1 FROM game_search gs
	        WHERE gs.game_id = g.id
	          AND gs.document @@ websearch_to_tsquery('pt_unaccent', @q)))`

type gameKeyset struct {
	after, order string
}

var gameKeysets = map[GameSort]gameKeyset{
	SortNewest: {
		after: `(g.created_at, g.id) < (@cursor_created_at::timestamptz, @cursor_id::uuid)`,
		order: `g.created_at DESC, g.id DESC`,
	},
	SortTitle: {
		after: `(g.title COLLATE "pt-PT-x-icu" > @cursor_title::text COLLATE "pt-PT-x-icu"
	            OR (g.title COLLATE "pt-PT-x-icu" = @cursor_title::text COLLATE "pt-PT-x-icu"
	                AND g.id > @cursor_id::uuid))`,
		order: `g.title COLLATE "pt-PT-x-icu", g.id`,
	},
	SortDuration: {
		after: `CASE WHEN @cursor_duration::int IS NULL
	            THEN s.duration_min IS NULL AND g.id > @cursor_id::uuid
	            ELSE s.duration_min IS NULL
	                 OR s.duration_min > @cursor_duration
	                 OR (s.duration_min = @cursor_duration AND g.id > @cursor_id::uuid)
	       END`,
		order: `s.duration_min ASC NULLS LAST, g.id`,
	},
}

func listGamesQuery(k gameKeyset) string {
	return gameColumns + gameSource + "\n\tWHERE" + gameVisibility + gameFilters + gameSearchMatch +
		"\n\t  AND (@cursor_id::uuid IS NULL OR " + k.after + ")" +
		"\n\tORDER BY " + k.order +
		"\n\tLIMIT @limit"
}

func keysetArgs(sort GameSort, c *GameCursor) map[string]any {
	args := map[string]any{"cursor_id": (*string)(nil)}
	if c != nil {
		args["cursor_id"] = &c.ID
	}

	switch sort {
	case SortNewest:
		var at *time.Time
		if c != nil {
			at = &c.CreatedAt
		}
		args["cursor_created_at"] = at
	case SortTitle:
		var title *string
		if c != nil {
			title = &c.Title
		}
		args["cursor_title"] = title
	case SortDuration:
		var d *int32
		if c != nil {
			d = c.DurationMin
		}
		args["cursor_duration"] = d
	}

	return args
}

const gameAuthorsQuery = `
	SELECT ga.game_id, u.id, u.name, u.img
	FROM game_authors ga
	JOIN users u ON u.id = ga.user_id
	WHERE ga.game_id = ANY($1::uuid[])
	ORDER BY ga.game_id, u.name COLLATE "pt-PT-x-icu", u.id`

func authorsByGame(
	ctx context.Context,
	q rowsQuerier,
	gameIDs []string,
) (map[string][]GameAuthor, error) {
	byGame := make(map[string][]GameAuthor, len(gameIDs))
	for _, id := range gameIDs {
		byGame[id] = []GameAuthor{}
	}

	if len(gameIDs) == 0 {
		return byGame, nil
	}

	rows, err := q.Query(ctx, gameAuthorsQuery, gameIDs)
	if err != nil {
		return nil, classify(err)
	}
	defer rows.Close()

	for rows.Next() {
		var gameID string
		var a GameAuthor
		if err := rows.Scan(&gameID, &a.ID, &a.Name, &a.Img); err != nil {
			return nil, classify(err)
		}
		byGame[gameID] = append(byGame[gameID], a)
	}
	if err := rows.Err(); err != nil {
		return nil, classify(err)
	}

	return byGame, nil
}

func attachCategories(ctx context.Context, pool *pgxpool.Pool, games []Game) error {
	if len(games) == 0 {
		return nil
	}

	ids := make([]string, len(games))
	for i, g := range games {
		ids[i] = g.ID
	}

	rows, err := pool.Query(ctx, gamesCategoriesQuery, ids)
	if err != nil {
		return classify(err)
	}

	type row struct {
		GameID string `db:"game_id"`
		GameCategory
	}

	flat, err := pgx.CollectRows(rows, pgx.RowToStructByName[row])
	if err != nil {
		return classify(err)
	}

	byGame := make(map[string][]GameCategory, len(games))
	for _, r := range flat {
		byGame[r.GameID] = append(byGame[r.GameID], r.GameCategory)
	}

	for i := range games {
		games[i].Categories = byGame[games[i].ID]
		if games[i].Categories == nil {
			games[i].Categories = []GameCategory{}
		}
	}

	return nil
}

const gamesCategoriesQuery = `
	SELECT gc.game_id, c.id, c.name, c.description, c.active, c.display_order,
	       f.id AS family_id, f.name AS family_name
	FROM game_categories gc
	JOIN categories c ON c.id = gc.category_id
	JOIN category_families f ON f.id = c.family_id
	WHERE gc.game_id = ANY($1::uuid[])
	ORDER BY gc.game_id, f.display_order, f.name, c.display_order, c.name`

func attachAuthors(ctx context.Context, pool *pgxpool.Pool, games []Game) error {
	if len(games) == 0 {
		return nil
	}

	ids := make([]string, len(games))
	for i, g := range games {
		ids[i] = g.ID
	}

	byGame, err := authorsByGame(ctx, pool, ids)
	if err != nil {
		return err
	}

	for i := range games {
		games[i].Authors = byGame[games[i].ID]
	}

	return nil
}

// GameCursor is the position of the last row a page returned
type GameCursor struct {
	Sort        GameSort
	CreatedAt   time.Time
	Title       string
	DurationMin *int32
	ID          string
}

const (
	// DefaultGameLimit is the page size for a request that asks for none.
	DefaultGameLimit int32 = 20

	MaxGameLimit int32 = 100
)

// GamePage is where to start and how much to read. The zero value is the first
// page at the default size.
type GamePage struct {
	Limit  int32
	Cursor *GameCursor
	Sort   GameSort
	Query  *string
}

// GameList is one page. Next is nil on the last page
type GameList struct {
	Games []Game
	Next  *GameCursor
}

// ListGames returns one page of the published games the filter admits, in the
// order page.Sort names, newest first by default. Drafts are invisible to this query.
func ListGames(
	ctx context.Context,
	pool *pgxpool.Pool,
	filter GameFilter,
	page GamePage,
	userID string,
) (GameList, error) {
	if err := checkFilterIDs(ctx, pool, filter); err != nil {
		return GameList{}, err
	}

	limit := page.Limit
	if limit <= 0 {
		limit = DefaultGameLimit
	}
	if limit > MaxGameLimit {
		limit = MaxGameLimit
	}

	sort := page.Sort
	if sort == "" {
		sort = SortNewest
	}
	k, ok := gameKeysets[sort]
	if !ok {
		return GameList{}, fmt.Errorf("unknown game sort %q", sort)
	}

	// One row past the page, and dropped below: it answers whether a further
	// page exists without a second count of the whole filtered set.
	args := filter.namedArgs()
	for name, value := range keysetArgs(sort, page.Cursor) {
		args[name] = value
	}
	args["q"] = page.Query
	args["limit"] = limit + 1
	args["viewer_id"] = userID

	rows, err := pool.Query(ctx, listGamesQuery(k), args)
	if err != nil {
		return GameList{}, classify(err)
	}

	games, err := pgx.CollectRows(rows, pgx.RowToStructByName[Game])
	if err != nil {
		return GameList{}, classify(err)
	}

	var next *GameCursor
	if int32(len(games)) > limit {
		games = games[:limit]
		last := games[len(games)-1]
		next = &GameCursor{
			Sort:        sort,
			CreatedAt:   last.CreatedAt,
			Title:       last.Title,
			DurationMin: last.DurationMin,
			ID:          last.ID,
		}
	}

	// After the page is trimmed, so the probe row past the end costs nothing.
	if err := attachAuthors(ctx, pool, games); err != nil {
		return GameList{}, err
	}

	if err := attachCategories(ctx, pool, games); err != nil {
		return GameList{}, err
	}

	return GameList{Games: games, Next: next}, nil
}

// UnknownFilterError reports filter ids that name no row.
// parameter that carried them
type UnknownFilterError struct {
	Field string
	IDs   []string
}

func (e *UnknownFilterError) Error() string {
	return "unknown " + e.Field + ": " + strings.Join(e.IDs, ", ")
}

const (
	unknownCategoryIDsQuery = `
		SELECT id FROM unnest($1::uuid[]) AS id
		EXCEPT
		SELECT id FROM categories`

	unknownLocationIDsQuery = `
		SELECT id FROM unnest($1::uuid[]) AS id
		EXCEPT
		SELECT id FROM locations`

	unknownMaterialIDsQuery = `
		SELECT id FROM unnest($1::uuid[]) AS id
		EXCEPT
		SELECT id FROM materials`
)

// checkFilterIDs rejects the whole filter if any id is absent. It costs one
// round trip per populated field, and none at all for an unfiltered list.
func checkFilterIDs(ctx context.Context, pool *pgxpool.Pool, filter GameFilter) error {
	if len(filter.CategoryIDs) > 0 {
		missing, err := unknownIDs(ctx, pool, unknownCategoryIDsQuery, filter.CategoryIDs)
		if err != nil {
			return err
		}
		if len(missing) > 0 {
			return &UnknownFilterError{Field: "category", IDs: missing}
		}
	}

	if len(filter.LocationIDs) > 0 {
		missing, err := unknownIDs(ctx, pool, unknownLocationIDsQuery, filter.LocationIDs)
		if err != nil {
			return err
		}
		if len(missing) > 0 {
			return &UnknownFilterError{Field: "location", IDs: missing}
		}
	}

	return nil
}

func unknownIDs(
	ctx context.Context,
	q rowsQuerier,
	query string,
	ids []string,
) ([]string, error) {
	rows, err := q.Query(ctx, query, ids)
	if err != nil {
		return nil, classify(err)
	}

	missing, err := pgx.CollectRows(rows, pgx.RowTo[pgtype.UUID])
	if err != nil {
		return nil, classify(err)
	}

	out := make([]string, 0, len(missing))
	for _, id := range missing {
		out = append(out, id.String())
	}

	return out, nil
}

// GameCategory is one category a game carries, with its family inlined so the
// client can group the list without a second request.
type GameCategory struct {
	ID           string `db:"id"`
	Name         string `db:"name"`
	Description  string `db:"description"`
	Active       bool   `db:"active"`
	DisplayOrder int32  `db:"display_order"`
	FamilyID     string `db:"family_id"`
	FamilyName   string `db:"family_name"`
}

// Location is one place a game can be played.
type Location struct {
	ID   string `db:"id"`
	Name string `db:"name"`
}

type GameMaterial struct {
	ID                     string `db:"id"`
	Name                   string `db:"name"`
	Description            string `db:"description"`
	QuantityBase           int32  `db:"quantity_base"`
	QuantityPerParticipant int32  `db:"quantity_per_participant"`
	Optional               bool   `db:"optional"`
}

type GameBlock struct {
	ID       string `db:"id"`
	Type     string `db:"type"`
	Content  string `db:"content"`
	Position int32  `db:"position"`
}

type GameDetail struct {
	Game
	Locations    []Location
	Materials    []GameMaterial
	Blocks       []GameBlock
	Variations   []Game
	Inspirations []Game
	Derivatives  []Game
}

const getGameInspirationsQuery = gameColumns + gameSource + `
	JOIN game_inspirations gi ON gi.inspiration_id = g.id
	WHERE gi.game_id = @game_id
	  AND` + gameVisibility + `
	ORDER BY g.title, g.id`

const getGameDerivativesQuery = gameColumns + gameSource + `
	JOIN game_inspirations gi ON gi.game_id = g.id
	WHERE gi.inspiration_id = @game_id
	  AND g.original_id IS NULL
	  AND` + gameVisibility + `
	ORDER BY g.title, g.id`

const getGameVariationsQuery = gameColumns + gameSource + `
	WHERE g.original_id = @game_id
	  AND` + gameVisibility + `
	ORDER BY g.created_at, g.id`

const getGameQuery = gameColumns + gameSource + `
	WHERE g.id = @game_id
	  AND` + gameVisibility

const getGameCategoriesQuery = `
	SELECT c.id, c.name, c.description, c.active, c.display_order,
	       f.id AS family_id, f.name AS family_name
	FROM game_categories gc
	JOIN categories c ON c.id = gc.category_id
	JOIN category_families f ON f.id = c.family_id
	WHERE gc.game_id = $1
	ORDER BY f.display_order, f.name, c.display_order, c.name`

const getGameLocationsQuery = `
	SELECT l.id, l.name
	FROM game_locations gl
	JOIN locations l ON l.id = gl.location_id
	WHERE gl.game_id = $1
	ORDER BY l.name`

const getGameMaterialRequirementsQuery = `
	SELECT m.id, m.name, m.description,
	       gm.quantity_base, gm.quantity_per_participant, gm.optional
	FROM game_materials gm
	JOIN materials m ON m.id = gm.material_id
	WHERE gm.game_id = $1
	ORDER BY m.name`

const getGameBlocksQuery = `
	SELECT b.id, b.type, b.content, b.position
	FROM blocks b
	WHERE b.game_id = $1
	ORDER BY b.position`

// GetGameByID returns one game with its categories, locations, materials and
// blocks.
func GetGameByID(
	ctx context.Context,
	pool *pgxpool.Pool,
	gameId string,
	userId string,
) (GameDetail, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return GameDetail{}, classify(err)
	}

	defer tx.Rollback(ctx)

	row, err := tx.Query(ctx, getGameQuery, pgx.StrictNamedArgs{
		"game_id":   gameId,
		"viewer_id": userId,
	})
	if err != nil {
		return GameDetail{}, classify(err)
	}

	game, err := pgx.CollectExactlyOneRow(row, pgx.RowToStructByName[Game])
	if err != nil {
		return GameDetail{}, classify(err)
	}

	byGame, err := authorsByGame(ctx, tx, []string{game.ID})
	if err != nil {
		return GameDetail{}, err
	}
	game.Authors = byGame[game.ID]

	categories, err := collectByGame[GameCategory](ctx, tx, getGameCategoriesQuery, gameId)
	if err != nil {
		return GameDetail{}, err
	}

	locations, err := collectByGame[Location](ctx, tx, getGameLocationsQuery, gameId)
	if err != nil {
		return GameDetail{}, err
	}

	materials, err := collectByGame[GameMaterial](
		ctx,
		tx,
		getGameMaterialRequirementsQuery,
		gameId,
	)
	if err != nil {
		return GameDetail{}, err
	}

	blocks, err := collectByGame[GameBlock](ctx, tx, getGameBlocksQuery, gameId)
	if err != nil {
		return GameDetail{}, err
	}

	game.Categories = categories

	rows, err := tx.Query(ctx, getGameVariationsQuery, pgx.StrictNamedArgs{
		"game_id":   gameId,
		"viewer_id": userId,
	})
	if err != nil {
		return GameDetail{}, classify(err)
	}

	variations, err := pgx.CollectRows(rows, pgx.RowToStructByName[Game])
	if err != nil {
		return GameDetail{}, classify(err)
	}
	if variations == nil {
		variations = []Game{}
	}

	rows, err = tx.Query(ctx, getGameInspirationsQuery, pgx.StrictNamedArgs{
		"game_id":   gameId,
		"viewer_id": userId,
	})
	if err != nil {
		return GameDetail{}, classify(err)
	}

	inspirations, err := pgx.CollectRows(rows, pgx.RowToStructByName[Game])
	if err != nil {
		return GameDetail{}, classify(err)
	}
	if inspirations == nil {
		inspirations = []Game{}
	}

	rows, err = tx.Query(ctx, getGameDerivativesQuery, pgx.StrictNamedArgs{
		"game_id":   gameId,
		"viewer_id": userId,
	})
	if err != nil {
		return GameDetail{}, classify(err)
	}

	derivatives, err := pgx.CollectRows(rows, pgx.RowToStructByName[Game])
	if err != nil {
		return GameDetail{}, classify(err)
	}
	if derivatives == nil {
		derivatives = []Game{}
	}

	return GameDetail{
		Game:         game,
		Locations:    locations,
		Materials:    materials,
		Blocks:       blocks,
		Variations:   variations,
		Inspirations: inspirations,
		Derivatives:  derivatives,
	}, nil
}

func collectByGame[T any](
	ctx context.Context,
	q rowsQuerier,
	query, gameId string,
) ([]T, error) {
	rows, err := q.Query(ctx, query, gameId)
	if err != nil {
		return nil, classify(err)
	}

	values, err := pgx.CollectRows(rows, pgx.RowToStructByName[T])
	if err != nil {
		return nil, classify(err)
	}

	if values == nil {
		values = []T{}
	}

	return values, nil
}

type Draft struct {
	Title           string
	Description     string
	Image           *string
	MinParticipants *int32
	MaxParticipants *int32
	DurationMin     *int32
	DurationMax     *int32
	NoMaterials     bool
	InspiredBy      *string
}

const createDraftQuery = `
	INSERT INTO games (
		title, description, image,
		min_participants, max_participants, duration_min, duration_max,
		no_materials, publish_state)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'draft')
	RETURNING id`

const createDraftAuthorQuery = `
	INSERT INTO game_authors (game_id, user_id) VALUES ($1, $2)`

func CreateDraft(
	ctx context.Context,
	pool *pgxpool.Pool,
	draft Draft,
	authorID string,
) (GameDetail, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return GameDetail{}, classify(err)
	}
	defer tx.Rollback(ctx)

	if err := lockImages(ctx, tx, derefImage(draft.Image)); err != nil {
		return GameDetail{}, err
	}

	var gameID string
	err = tx.QueryRow(ctx, createDraftQuery,
		draft.Title, draft.Description, draft.Image,
		draft.MinParticipants, draft.MaxParticipants,
		draft.DurationMin, draft.DurationMax,
		draft.NoMaterials).Scan(&gameID)
	if err != nil {
		return GameDetail{}, classify(err)
	}

	if draft.InspiredBy != nil {
		ids := []string{*draft.InspiredBy}
		if err := requireInspirations(ctx, tx, ids, authorID); err != nil {
			return GameDetail{}, err
		}
		if err := insertInspirations(ctx, tx, gameID, ids); err != nil {
			return GameDetail{}, err
		}
	}

	return creditAuthor(ctx, pool, tx, gameID, authorID)
}

// creditAuthor credits the caller on a game just inserted in tx, commits, and
// reads the game back through GetGameByID, so a created game answers in the
// same shape as every other read of one.
func creditAuthor(
	ctx context.Context,
	pool *pgxpool.Pool,
	tx pgx.Tx,
	gameID string,
	authorID string,
) (GameDetail, error) {
	if _, err := tx.Exec(ctx, createDraftAuthorQuery, gameID, authorID); err != nil {
		return GameDetail{}, classify(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return GameDetail{}, classify(err)
	}

	return GetGameByID(ctx, pool, gameID, authorID)
}

const createVariantQuery = `
	INSERT INTO games (
		title, description, image,
		min_participants, max_participants, duration_min, duration_max,
		no_materials, publish_state, original_id)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'draft', $9)
	RETURNING id`

func CreateVariant(
	ctx context.Context,
	pool *pgxpool.Pool,
	originalID string,
	draft Draft,
	authorID string,
) (GameDetail, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return GameDetail{}, classify(err)
	}
	defer tx.Rollback(ctx)

	if err := lockImages(ctx, tx, derefImage(draft.Image)); err != nil {
		return GameDetail{}, err
	}

	if err := requireVisibleGame(ctx, tx, originalID, authorID); err != nil {
		return GameDetail{}, err
	}

	var gameID string
	err = tx.QueryRow(ctx, createVariantQuery,
		draft.Title, draft.Description, draft.Image,
		draft.MinParticipants, draft.MaxParticipants,
		draft.DurationMin, draft.DurationMax,
		draft.NoMaterials, originalID).Scan(&gameID)
	if err != nil {
		return GameDetail{}, classify(err)
	}

	return creditAuthor(ctx, pool, tx, gameID, authorID)
}

// Optional used to distinguish absent from nul
type GameEdit struct {
	Title           optional.Value[string]
	Description     optional.Value[string]
	Image           optional.Value[string]
	MinParticipants optional.Value[int32]
	MaxParticipants optional.Value[int32]
	DurationMin     optional.Value[int32]
	DurationMax     optional.Value[int32]
	NoMaterials     optional.Value[bool]
}

type assignable interface {
	IsSet() bool
	Arg() any
}

// assignments returns one SET clause per named field, with the arguments to
// match. Only the named fields appear: a column nobody mentioned is a column
// the UPDATE never touches, which is what makes absent different from null.
func (e GameEdit) assignments() ([]string, pgx.StrictNamedArgs) {
	fields := []struct {
		column string
		value  assignable
	}{
		{"title", e.Title},
		{"description", e.Description},
		{"image", e.Image},
		{"min_participants", e.MinParticipants},
		{"max_participants", e.MaxParticipants},
		{"duration_min", e.DurationMin},
		{"duration_max", e.DurationMax},
		{"no_materials", e.NoMaterials},
	}

	sets := make([]string, 0, len(fields))
	args := make(pgx.StrictNamedArgs, len(fields))

	for _, f := range fields {
		if !f.value.IsSet() {
			continue
		}

		args[f.column] = f.value.Arg()
		sets = append(sets, f.column+" = @"+f.column)
	}

	return sets, args
}

func EditGame(
	ctx context.Context,
	pool *pgxpool.Pool,
	gameID string,
	edit GameEdit,
	userID string,
) (GameDetail, error) {
	sets, args := edit.assignments()

	if len(sets) == 0 {
		return GetGameByID(ctx, pool, gameID, userID)
	}

	args["game_id"] = gameID
	args["viewer_id"] = userID

	query := `
	UPDATE games AS g
	SET ` + strings.Join(sets, ", ") + `
	WHERE g.id = @game_id
	  AND ` + gameAuthorship

	tx, err := pool.Begin(ctx)
	if err != nil {
		return GameDetail{}, classify(err)
	}
	defer tx.Rollback(ctx)

	image, _ := edit.Image.Get()
	if err := lockImages(ctx, tx, image); err != nil {
		return GameDetail{}, err
	}

	tag, err := tx.Exec(ctx, query, args)
	if err != nil {
		return GameDetail{}, classifyInUse(err)
	}

	if tag.RowsAffected() == 0 {
		return GameDetail{}, ErrNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return GameDetail{}, classify(err)
	}

	return GetGameByID(ctx, pool, gameID, userID)
}

const gameAuthorQuery = `
	SELECT ` + gameAuthorship + `
	FROM games g
	WHERE g.id = @game_id
	  AND` + gameVisibility

// rowQuerier is the one method the authorship check needs, so the check can
// run against the pool on its own or inside a transaction that is about to
// write.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type rowsQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

const gameVisibleQuery = `
	SELECT true
	FROM games g
	WHERE g.id = @game_id
	  AND` + gameVisibility

func requireVisibleGame(
	ctx context.Context,
	q rowQuerier,
	gameID string,
	userID string,
) error {
	var visible bool

	err := q.QueryRow(ctx, gameVisibleQuery, pgx.StrictNamedArgs{
		"game_id":   gameID,
		"viewer_id": userID,
	}).Scan(&visible)
	if err != nil {
		return classify(err)
	}

	return nil
}

func AuthorizeGameWrite(
	ctx context.Context,
	pool *pgxpool.Pool,
	gameID string,
	userID string,
) error {
	return authorizeGameWrite(ctx, pool, gameID, userID)
}

func authorizeGameWrite(
	ctx context.Context,
	q rowQuerier,
	gameID string,
	userID string,
) error {
	var authored bool

	err := q.QueryRow(ctx, gameAuthorQuery, pgx.StrictNamedArgs{
		"game_id":   gameID,
		"viewer_id": userID,
	}).Scan(&authored)
	if err != nil {
		return classify(err)
	}

	if !authored {
		return ErrForbidden
	}

	return nil
}

type GameBlockInput struct {
	ID      string
	Type    string
	Content string
}

// UnknownBlockError names a block the request claimed to be editing that this
// game does not have. It unwraps to ErrInvalid: the game is there and the
// caller may write it, so the request is unprocessable rather than missing.
type UnknownBlockError struct {
	ID string
}

func (e *UnknownBlockError) Error() string {
	return "unknown block: " + e.ID
}

func (e *UnknownBlockError) Unwrap() error {
	return ErrInvalid
}

const (
	deleteRemovedBlocksQuery = `
		DELETE FROM blocks
		WHERE game_id = @game_id
		  AND NOT (id = ANY (@keep::uuid[]))`

	updateBlockQuery = `
		UPDATE blocks
		SET type = @type, content = @content, position = @position
		WHERE id = @id AND game_id = @game_id`

	insertBlockQuery = `
		INSERT INTO blocks (game_id, type, content, position)
		VALUES (@game_id, @type, @content, @position)`
)

func EditGameBlocks(
	ctx context.Context,
	pool *pgxpool.Pool,
	gameID string,
	blocks []GameBlockInput,
	userID string,
) (GameDetail, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return GameDetail{}, classify(err)
	}
	defer tx.Rollback(ctx)

	if err := authorizeGameWrite(ctx, tx, gameID, userID); err != nil {
		return GameDetail{}, err
	}

	var images []string
	for _, b := range blocks {
		if b.Type == "image" {
			images = append(images, b.Content)
		}
	}
	if err := lockImages(ctx, tx, images...); err != nil {
		return GameDetail{}, err
	}

	keep := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if b.ID != "" {
			keep = append(keep, b.ID)
		}
	}

	_, err = tx.Exec(ctx, deleteRemovedBlocksQuery, pgx.StrictNamedArgs{
		"game_id": gameID,
		"keep":    keep,
	})
	if err != nil {
		return GameDetail{}, classify(err)
	}

	for i, b := range blocks {
		position := int32(i)

		if b.ID == "" {
			_, err = tx.Exec(ctx, insertBlockQuery, pgx.StrictNamedArgs{
				"game_id":  gameID,
				"type":     b.Type,
				"content":  b.Content,
				"position": position,
			})
			if err != nil {
				return GameDetail{}, classify(err)
			}
			continue
		}

		tag, err := tx.Exec(ctx, updateBlockQuery, pgx.StrictNamedArgs{
			"id":       b.ID,
			"game_id":  gameID,
			"type":     b.Type,
			"content":  b.Content,
			"position": position,
		})
		if err != nil {
			return GameDetail{}, classify(err)
		}

		if tag.RowsAffected() == 0 {
			return GameDetail{}, &UnknownBlockError{ID: b.ID}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return GameDetail{}, classify(err)
	}

	return GetGameByID(ctx, pool, gameID, userID)
}

// UnknownAssociationError names ids a replace listed that is not present in any row.
// It unwraps to ErrInvalid
type UnknownAssociationError struct {
	Field string
	IDs   []string
}

func (e *UnknownAssociationError) Error() string {
	return "unknown " + e.Field + ": " + strings.Join(e.IDs, ", ")
}

func (e *UnknownAssociationError) Unwrap() error {
	return ErrInvalid
}

// checkAssociationIDs rejects the whole list if any id is absent.
func checkAssociationIDs(
	ctx context.Context,
	q rowsQuerier,
	query, field string,
	ids []string,
) error {
	if len(ids) == 0 {
		return nil
	}

	missing, err := unknownIDs(ctx, q, query, ids)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		return &UnknownAssociationError{Field: field, IDs: missing}
	}

	return nil
}

const (
	deleteRemovedGameCategoriesQuery = `
		DELETE FROM game_categories
		WHERE game_id = @game_id
		  AND NOT (category_id = ANY (@keep::uuid[]))`

	insertGameCategoriesQuery = `
		INSERT INTO game_categories (game_id, category_id)
		SELECT @game_id, id FROM unnest(@category_ids::uuid[]) AS id
		ON CONFLICT DO NOTHING`
)

func EditGameCategories(
	ctx context.Context,
	pool *pgxpool.Pool,
	gameID string,
	categoryIDs []string,
	userID string,
) (GameDetail, error) {
	// A nil slice reaches Postgres as NULL, and NOT (x = ANY (NULL)) is NULL
	// rather than true: the delete below would match nothing and the replace
	// would silently keep the set it was asked to clear.
	if categoryIDs == nil {
		categoryIDs = []string{}
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return GameDetail{}, classify(err)
	}
	defer tx.Rollback(ctx)

	if err := authorizeGameWrite(ctx, tx, gameID, userID); err != nil {
		return GameDetail{}, err
	}

	err = checkAssociationIDs(ctx, tx, unknownCategoryIDsQuery, "category", categoryIDs)
	if err != nil {
		return GameDetail{}, err
	}

	_, err = tx.Exec(ctx, deleteRemovedGameCategoriesQuery, pgx.StrictNamedArgs{
		"game_id": gameID,
		"keep":    categoryIDs,
	})
	if err != nil {
		return GameDetail{}, classify(err)
	}

	if len(categoryIDs) > 0 {
		_, err = tx.Exec(ctx, insertGameCategoriesQuery, pgx.StrictNamedArgs{
			"game_id":      gameID,
			"category_ids": categoryIDs,
		})
		if err != nil {
			return GameDetail{}, classify(err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return GameDetail{}, classify(err)
	}

	return GetGameByID(ctx, pool, gameID, userID)
}

const (
	unknownInspirationIDsQuery = `
		SELECT id FROM unnest(@ids::uuid[]) AS id
		EXCEPT
		SELECT g.id FROM games g
		WHERE g.original_id IS NULL
		  AND` + gameVisibility

	deleteRemovedGameInspirationsQuery = `
		DELETE FROM game_inspirations gi
		USING games g
		WHERE gi.game_id = @game_id
		  AND g.id = gi.inspiration_id
		  AND NOT (gi.inspiration_id = ANY (@keep::uuid[]))
		  AND` + gameVisibility

	insertGameInspirationsQuery = `
		INSERT INTO game_inspirations (game_id, inspiration_id)
		SELECT @game_id, id FROM unnest(@inspiration_ids::uuid[]) AS id
		ON CONFLICT DO NOTHING`
)

func requireInspirations(ctx context.Context, tx pgx.Tx, ids []string, userID string) error {
	rows, err := tx.Query(ctx, unknownInspirationIDsQuery, pgx.StrictNamedArgs{
		"ids":       ids,
		"viewer_id": userID,
	})
	if err != nil {
		return classify(err)
	}

	missing, err := pgx.CollectRows(rows, pgx.RowTo[pgtype.UUID])
	if err != nil {
		return classify(err)
	}
	if len(missing) == 0 {
		return nil
	}

	unknown := make([]string, 0, len(missing))
	for _, id := range missing {
		unknown = append(unknown, id.String())
	}

	return &UnknownAssociationError{Field: "inspiration", IDs: unknown}
}

func insertInspirations(ctx context.Context, tx pgx.Tx, gameID string, ids []string) error {
	_, err := tx.Exec(ctx, insertGameInspirationsQuery, pgx.StrictNamedArgs{
		"game_id":         gameID,
		"inspiration_ids": ids,
	})
	if err != nil {
		return classify(err)
	}

	return nil
}

func EditGameInspirations(
	ctx context.Context,
	pool *pgxpool.Pool,
	gameID string,
	inspirationIDs []string,
	userID string,
) (GameDetail, error) {
	if inspirationIDs == nil {
		inspirationIDs = []string{}
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return GameDetail{}, classify(err)
	}
	defer tx.Rollback(ctx)

	if err := authorizeGameWrite(ctx, tx, gameID, userID); err != nil {
		return GameDetail{}, err
	}

	if len(inspirationIDs) > 0 {
		if err := requireInspirations(ctx, tx, inspirationIDs, userID); err != nil {
			return GameDetail{}, err
		}
	}

	_, err = tx.Exec(ctx, deleteRemovedGameInspirationsQuery, pgx.StrictNamedArgs{
		"game_id":   gameID,
		"keep":      inspirationIDs,
		"viewer_id": userID,
	})
	if err != nil {
		return GameDetail{}, classify(err)
	}

	if len(inspirationIDs) > 0 {
		if err := insertInspirations(ctx, tx, gameID, inspirationIDs); err != nil {
			return GameDetail{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return GameDetail{}, classify(err)
	}

	return GetGameByID(ctx, pool, gameID, userID)
}

const (
	deleteRemovedGameLocationsQuery = `
		DELETE FROM game_locations
		WHERE game_id = @game_id
		  AND NOT (location_id = ANY (@keep::uuid[]))`

	insertGameLocationsQuery = `
		INSERT INTO game_locations (game_id, location_id)
		SELECT @game_id, id FROM unnest(@location_ids::uuid[]) AS id
		ON CONFLICT DO NOTHING`
)

func EditGameLocations(
	ctx context.Context,
	pool *pgxpool.Pool,
	gameID string,
	locationIDs []string,
	userID string,
) (GameDetail, error) {
	// A nil slice reaches Postgres as NULL, and NOT (x = ANY (NULL)) is NULL
	// rather than true: the delete below would match nothing and the replace
	// would silently keep the set it was asked to clear.
	if locationIDs == nil {
		locationIDs = []string{}
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return GameDetail{}, classify(err)
	}
	defer tx.Rollback(ctx)

	if err := authorizeGameWrite(ctx, tx, gameID, userID); err != nil {
		return GameDetail{}, err
	}

	err = checkAssociationIDs(ctx, tx, unknownLocationIDsQuery, "location", locationIDs)
	if err != nil {
		return GameDetail{}, err
	}

	_, err = tx.Exec(ctx, deleteRemovedGameLocationsQuery, pgx.StrictNamedArgs{
		"game_id": gameID,
		"keep":    locationIDs,
	})
	if err != nil {
		return GameDetail{}, classify(err)
	}

	if len(locationIDs) > 0 {
		_, err = tx.Exec(ctx, insertGameLocationsQuery, pgx.StrictNamedArgs{
			"game_id":      gameID,
			"location_ids": locationIDs,
		})
		if err != nil {
			return GameDetail{}, classify(err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return GameDetail{}, classify(err)
	}

	return GetGameByID(ctx, pool, gameID, userID)
}

type GameMaterialInput struct {
	ID                     string
	QuantityBase           int32
	QuantityPerParticipant int32
	Optional               bool
}

const (
	deleteRemovedGameMaterialsQuery = `
		DELETE FROM game_materials
		WHERE game_id = @game_id
		  AND NOT (material_id = ANY (@keep::uuid[]))`

	insertGameMaterialsQuery = `
		INSERT INTO game_materials (
			game_id, material_id,
			quantity_base, quantity_per_participant, optional)
		SELECT @game_id, m.id,
		       m.quantity_base, m.quantity_per_participant, m.optional
		FROM unnest(
			@material_ids::uuid[],
			@quantity_base::int[],
			@quantity_per_participant::int[],
			@optional::bool[]
		) AS m(id, quantity_base, quantity_per_participant, optional)
		ON CONFLICT (game_id, material_id) DO UPDATE
		SET quantity_base            = EXCLUDED.quantity_base,
		    quantity_per_participant = EXCLUDED.quantity_per_participant,
		    optional                 = EXCLUDED.optional`
)

func EditGameMaterials(
	ctx context.Context,
	pool *pgxpool.Pool,
	gameID string,
	materials []GameMaterialInput,
	userID string,
) (GameDetail, error) {
	ids := make([]string, 0, len(materials))
	base := make([]int32, 0, len(materials))
	perParticipant := make([]int32, 0, len(materials))
	optional := make([]bool, 0, len(materials))

	for _, m := range materials {
		ids = append(ids, m.ID)
		base = append(base, m.QuantityBase)
		perParticipant = append(perParticipant, m.QuantityPerParticipant)
		optional = append(optional, m.Optional)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return GameDetail{}, classify(err)
	}
	defer tx.Rollback(ctx)

	if err := authorizeGameWrite(ctx, tx, gameID, userID); err != nil {
		return GameDetail{}, err
	}

	if err := checkAssociationIDs(ctx, tx, unknownMaterialIDsQuery, "material", ids); err != nil {
		return GameDetail{}, err
	}

	_, err = tx.Exec(ctx, deleteRemovedGameMaterialsQuery, pgx.StrictNamedArgs{
		"game_id": gameID,
		"keep":    ids,
	})
	if err != nil {
		return GameDetail{}, classify(err)
	}

	if len(materials) > 0 {
		_, err = tx.Exec(ctx, insertGameMaterialsQuery, pgx.StrictNamedArgs{
			"game_id":                  gameID,
			"material_ids":             ids,
			"quantity_base":            base,
			"quantity_per_participant": perParticipant,
			"optional":                 optional,
		})
		if err != nil {
			return GameDetail{}, classify(err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return GameDetail{}, classify(err)
	}

	return GetGameByID(ctx, pool, gameID, userID)
}

const setPublishStateQuery = `
	UPDATE games
	SET publish_state = @state
	WHERE id = @game_id`

// setPublishState moves a game between 'draft' and 'published'. The state is
// the caller's and never the request's, so only the two wrappers below decide
// what can reach the CHECK constraint.
func setPublishState(
	ctx context.Context,
	pool *pgxpool.Pool,
	gameID string,
	userID string,
	state string,
) (GameDetail, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return GameDetail{}, classify(err)
	}
	defer tx.Rollback(ctx)

	if err := authorizeGameWrite(ctx, tx, gameID, userID); err != nil {
		return GameDetail{}, err
	}

	_, err = tx.Exec(ctx, setPublishStateQuery, pgx.StrictNamedArgs{
		"game_id": gameID,
		"state":   state,
	})
	if err != nil {
		return GameDetail{}, classifyInUse(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return GameDetail{}, classify(err)
	}

	return GetGameByID(ctx, pool, gameID, userID)
}

func PublishGame(
	ctx context.Context,
	pool *pgxpool.Pool,
	gameID string,
	userID string,
) (GameDetail, error) {
	return setPublishState(ctx, pool, gameID, userID, "published")
}

func UnpublishGame(
	ctx context.Context,
	pool *pgxpool.Pool,
	gameID string,
	userID string,
) (GameDetail, error) {
	return setPublishState(ctx, pool, gameID, userID, "draft")
}

const duplicateGameQuery = `
	INSERT INTO games (
		title, description, image,
		min_participants, max_participants, duration_min, duration_max,
		no_materials, publish_state)
	SELECT g.title || ' (cópia)', g.description, g.image,
	       s.min_participants, s.max_participants, s.duration_min, s.duration_max,
	       g.no_materials, 'draft'
	` + gameSource + `
	WHERE g.id = @game_id
	  AND` + gameVisibility + `
	RETURNING id`

var duplicateGameCopyQueries = []string{
	`INSERT INTO game_categories (game_id, category_id)
	 SELECT $2, category_id FROM game_categories WHERE game_id = $1`,
	`INSERT INTO game_locations (game_id, location_id)
	 SELECT $2, location_id FROM game_locations WHERE game_id = $1`,
	`INSERT INTO game_materials (game_id, material_id, quantity_base, quantity_per_participant, optional)
	 SELECT $2, material_id, quantity_base, quantity_per_participant, optional
	 FROM game_materials WHERE game_id = $1`,
	`INSERT INTO blocks (game_id, type, content, position)
	 SELECT $2, type, content, position FROM blocks WHERE game_id = $1`,
}

const gameImagesQuery = `
	SELECT image FROM games WHERE id = $1 AND image IS NOT NULL
	UNION ALL
	SELECT content FROM blocks WHERE game_id = $1 AND type = 'image'`

func lockSourceImages(ctx context.Context, tx pgx.Tx, gameID string) error {
	locked := map[string]bool{}

	for {
		rows, err := tx.Query(ctx, gameImagesQuery, gameID)
		if err != nil {
			return classify(err)
		}
		urls, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return classify(err)
		}

		var fresh []string
		for _, url := range urls {
			if !locked[url] {
				locked[url] = true
				fresh = append(fresh, url)
			}
		}
		if len(fresh) == 0 {
			return nil
		}

		if err := lockImages(ctx, tx, fresh...); err != nil {
			return err
		}
	}
}

func DuplicateGame(
	ctx context.Context,
	pool *pgxpool.Pool,
	gameID string,
	authorID string,
) (GameDetail, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return GameDetail{}, classify(err)
	}
	defer tx.Rollback(ctx)

	if err := lockSourceImages(ctx, tx, gameID); err != nil {
		return GameDetail{}, err
	}

	var copyID string
	err = tx.QueryRow(ctx, duplicateGameQuery, pgx.StrictNamedArgs{
		"game_id":   gameID,
		"viewer_id": authorID,
	}).Scan(&copyID)
	if err != nil {
		return GameDetail{}, classify(err)
	}

	for _, query := range duplicateGameCopyQueries {
		if _, err := tx.Exec(ctx, query, gameID, copyID); err != nil {
			return GameDetail{}, classify(err)
		}
	}

	return creditAuthor(ctx, pool, tx, copyID, authorID)
}

const lockGameFamilyQuery = `
	SELECT id FROM games
	WHERE id = @game_id OR original_id = @game_id
	ORDER BY id
	FOR UPDATE`

const deleteGamesQuery = `
	WITH deleted AS (
		DELETE FROM games WHERE id = ANY(@ids::uuid[])
		RETURNING id, image
	)
	SELECT image FROM deleted WHERE image IS NOT NULL
	UNION ALL
	SELECT content FROM blocks
	WHERE type = 'image' AND game_id IN (SELECT id FROM deleted)`

func DeleteGame(
	ctx context.Context,
	pool *pgxpool.Pool,
	gameID string,
	withVariations bool,
) ([]string, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, classify(err)
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, lockGameFamilyQuery, pgx.StrictNamedArgs{"game_id": gameID})
	if err != nil {
		return nil, classify(err)
	}
	family, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, classify(err)
	}

	if !slices.Contains(family, gameID) {
		return nil, ErrNotFound
	}

	if !withVariations && len(family) > 1 {
		return nil, constraintErr("games_has_variations", ErrInUse)
	}

	rows, err = tx.Query(ctx, deleteGamesQuery, pgx.StrictNamedArgs{"ids": family})
	if err != nil {
		return nil, classifyInUse(err)
	}
	images, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, classifyInUse(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, classify(err)
	}

	return images, nil
}

func ReleaseImages(
	ctx context.Context,
	pool *pgxpool.Pool,
	urls []string,
	remove func(url string),
) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return classify(err)
	}
	defer tx.Rollback(ctx)

	if err := lockImages(ctx, tx, urls...); err != nil {
		return err
	}

	for _, url := range urls {
		used, err := ImageInUse(ctx, tx, url)
		if err != nil {
			return err
		}
		if !used {
			remove(url)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return classify(err)
	}

	return nil
}

func ImageInUse(ctx context.Context, db rowQuerier, url string) (bool, error) {
	var used bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM games WHERE image = $1)
		    OR EXISTS (SELECT 1 FROM blocks WHERE type = 'image' AND content = $1)`,
		url).Scan(&used)
	if err != nil {
		return false, classify(err)
	}

	return used, nil
}
