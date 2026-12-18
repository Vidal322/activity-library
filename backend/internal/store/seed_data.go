package store

// Development sample data. IDs are fixed rather than generated so that
// re-seeding is a no-op, tests can reference known rows, and a demo link keeps
// working across a database reset.
//
// The prefix of each UUID identifies the table: 1 users, 2 category families,
// 3 categories, 4 locations, 5 materials, 6 games.

const (
	userAna   = "10000000-0000-7000-8000-000000000001"
	userBruno = "10000000-0000-7000-8000-000000000002"

	familyPurpose = "20000000-0000-7000-8000-000000000001"
	familyEnergy  = "20000000-0000-7000-8000-000000000002"

	catIcebreaker   = "30000000-0000-7000-8000-000000000001"
	catTeamBuilding = "30000000-0000-7000-8000-000000000002"
	catReflection   = "30000000-0000-7000-8000-000000000003"
	catCalm         = "30000000-0000-7000-8000-000000000004"
	catActive       = "30000000-0000-7000-8000-000000000005"

	locIndoor     = "40000000-0000-7000-8000-000000000001"
	locOutdoor    = "40000000-0000-7000-8000-000000000002"
	locSportsHall = "40000000-0000-7000-8000-000000000003"

	matRope      = "50000000-0000-7000-8000-000000000001"
	matBlindfold = "50000000-0000-7000-8000-000000000002"
	matBall      = "50000000-0000-7000-8000-000000000003"
	matPaper     = "50000000-0000-7000-8000-000000000004"

	gameHumanKnot      = "60000000-0000-7000-8000-000000000001"
	gameHumanKnotLarge = "60000000-0000-7000-8000-000000000002"
	gameBlindfoldMaze  = "60000000-0000-7000-8000-000000000003"
	gameCircleOfWords  = "60000000-0000-7000-8000-000000000004"

	imageHumanKnot      = "/uploads/997b2162669a6d44cd1fb572c80a3405.webp"
	imageHumanKnotLarge = "/uploads/96bd4b9e739bba40b4f08668061431ca.webp"
	imageBlindfoldMaze  = "/uploads/44a46675f62a2b70e3ecb676e19a493a.webp"
	imageCircleOfWords  = "/uploads/6fe2cfdc3cad93c50e2113c87e0924f1.webp"
)

type seedUser struct {
	ID    string
	Name  string
	Email string
	Img   *string
	// Role is spelled out for every seed user rather than left to the column
	// default. The default is 'outsider', which sees no games, so a seeded
	// database with no roles set would come up empty the day auth lands.
	Role string
}

type seedFamily struct {
	ID           string
	Name         string
	DisplayOrder int
}

type seedCategory struct {
	ID           string
	FamilyID     string
	Name         string
	Description  string
	Active       bool
	DisplayOrder int
}

type seedNamed struct {
	ID   string
	Name string
}

type seedMaterial struct {
	ID          string
	Name        string
	Description string
}

type seedGameMaterial struct {
	MaterialID             string
	QuantityBase           int
	QuantityPerParticipant int
	Optional               bool
}

type seedBlock struct {
	ID       string
	Type     string
	Content  string
	Position int
}

type seedGame struct {
	ID              string
	Title           string
	Description     string
	Authors         []string
	Image           *string
	MinParticipants *int
	MaxParticipants *int
	DurationMin     *int
	DurationMax     *int
	NoMaterials     bool
	PublishState    string
	OriginalID      *string

	Categories   []string
	Locations    []string
	Inspirations []string
	Materials    []seedGameMaterial
	Blocks       []seedBlock
}

func ptr[T any](v T) *T { return &v }

// One admin and one member: the development dataset needs an admin to exercise
// the door (inviting, promoting, removing) and a plain member to be on the other
// side of it.
var seedUsers = []seedUser{
	{ID: userAna, Name: "Ana Marques", Email: "ana@example.com", Role: "admin"},
	{ID: userBruno, Name: "Bruno Costa", Email: "bruno@example.com", Role: "member"},
}

var seedFamilies = []seedFamily{
	{ID: familyPurpose, Name: "Objetivo", DisplayOrder: 0},
	{ID: familyEnergy, Name: "Energia", DisplayOrder: 1},
}

var seedCategories = []seedCategory{
	{
		ID:           catIcebreaker,
		FamilyID:     familyPurpose,
		Name:         "Quebra-gelo",
		Description:  "Ajuda um grupo novo a começar a conversar.",
		Active:       true,
		DisplayOrder: 0,
	},
	{
		ID:           catTeamBuilding,
		FamilyID:     familyPurpose,
		Name:         "Espírito de equipa",
		Description:  "Cria confiança e cooperação.",
		Active:       true,
		DisplayOrder: 1,
	},
	{
		ID:           catReflection,
		FamilyID:     familyPurpose,
		Name:         "Reflexão",
		Description:  "Termina a sessão com um olhar sobre o que se viveu.",
		Active:       true,
		DisplayOrder: 2,
	},
	{
		ID:           catCalm,
		FamilyID:     familyEnergy,
		Name:         "Calmo",
		Description:  "Pouco movimento, adequado depois das refeições.",
		Active:       true,
		DisplayOrder: 0,
	},
	{
		ID:           catActive,
		FamilyID:     familyEnergy,
		Name:         "Ativo",
		Description:  "Aumenta a energia do grupo.",
		Active:       true,
		DisplayOrder: 1,
	},
}

var seedLocations = []seedNamed{
	{ID: locIndoor, Name: "Interior"},
	{ID: locOutdoor, Name: "Exterior"},
	{ID: locSportsHall, Name: "Pavilhão"},
}

var seedMaterials = []seedMaterial{
	{ID: matRope, Name: "Corda", Description: "Cerca de 10 metros, macia o suficiente para agarrar."},
	{ID: matBlindfold, Name: "Venda", Description: "Um pano opaco ou máscara de dormir."},
	{ID: matBall, Name: "Bola", Description: "Qualquer bola macia que possa ser atirada dentro de casa."},
	{ID: matPaper, Name: "Folha de papel", Description: "Uma folha A4 em branco."},
}

var seedGames = []seedGame{
	{
		ID:              gameHumanKnot,
		Image:           ptr(imageHumanKnot),
		Title:           "Nó humano",
		Description:     "O grupo emaranha-se ao dar as mãos através do círculo e depois desemaranha-se sem se soltar.",
		Authors:         []string{userAna},
		MinParticipants: ptr(6),
		MaxParticipants: ptr(16),
		DurationMin:     ptr(10),
		DurationMax:     ptr(20),
		NoMaterials:     true,
		PublishState:    "published",
		Categories:      []string{catIcebreaker, catTeamBuilding, catActive},
		Locations:       []string{locIndoor, locOutdoor},
		Blocks: []seedBlock{
			{
				ID:       "70000000-0000-7000-8000-000000000001",
				Type:     "heading",
				Content:  "Preparação",
				Position: 0,
			},
			{
				ID:       "70000000-0000-7000-8000-000000000002",
				Type:     "paragraph",
				Content:  "Peça a todos que formem um círculo fechado, ombro com ombro.",
				Position: 1,
			},
			{
				ID:       "70000000-0000-7000-8000-000000000003",
				Type:     "steps",
				Content:  "Estica a mão direita e dá a mão a outra pessoa.\nEstica a mão esquerda e dá a mão a uma pessoa diferente.\nDesemaranhem-se sem soltar nenhuma das mãos.",
				Position: 2,
			},
			{
				ID:       "70000000-0000-7000-8000-000000000004",
				Type:     "note",
				Content:  "Se o grupo não conseguir desemaranhar-se ao fim de dez minutos, deixe um par soltar-se e voltar a dar as mãos.",
				Position: 3,
			},
			{
				ID:       "70000000-0000-7000-8000-000000000009",
				Type:     "image",
				Content:  imageHumanKnot,
				Position: 4,
			},
		},
	},
	{
		ID:           gameHumanKnotLarge,
		Image:        ptr(imageHumanKnotLarge),
		Title:        "Nó humano: grupo grande",
		Description:  "Dois nós competem para se desemaranhar e depois juntam-se num só.",
		Authors:      []string{userAna},
		OriginalID:   ptr(gameHumanKnot),
		NoMaterials:  true,
		PublishState: "published",
		Categories:   []string{catTeamBuilding, catActive},
		Locations:    []string{locSportsHall},
	},
	// Two authors, so the development data covers the case a single column
	// could not express.
	{
		ID:              gameBlindfoldMaze,
		Image:           ptr(imageBlindfoldMaze),
		Title:           "Labirinto às cegas",
		Description:     "Jogadores de olhos vendados atravessam um labirinto de cordas guiados apenas pela voz de um colega.",
		Authors:         []string{userBruno, userAna},
		MinParticipants: ptr(4),
		MaxParticipants: ptr(20),
		DurationMin:     ptr(20),
		DurationMax:     ptr(40),
		PublishState:    "published",
		Categories:      []string{catTeamBuilding, catActive},
		Locations:       []string{locOutdoor, locSportsHall},
		Inspirations:    []string{gameHumanKnot},
		Materials: []seedGameMaterial{
			{MaterialID: matBlindfold, QuantityPerParticipant: 1},
			{MaterialID: matRope, QuantityBase: 2},
			{MaterialID: matBall, QuantityBase: 1, Optional: true},
		},
		Blocks: []seedBlock{
			{
				ID:       "70000000-0000-7000-8000-000000000005",
				Type:     "heading",
				Content:  "Antes de começar",
				Position: 0,
			},
			{
				ID:       "70000000-0000-7000-8000-000000000006",
				Type:     "bullet_points",
				Content:  "Estenda a corda como um caminho sinuoso.\nFormem pares.\nCombinem um sinal que pare o jogo de imediato.",
				Position: 1,
			},
			{
				ID:       "70000000-0000-7000-8000-000000000007",
				Type:     "paragraph",
				Content:  "Um dos parceiros tem os olhos vendados; o outro só pode falar, nunca tocar.",
				Position: 2,
			},
		},
	},
	{
		ID:              gameCircleOfWords,
		Image:           ptr(imageCircleOfWords),
		Title:           "Roda de palavras",
		Description:     "Uma ronda final em que cada pessoa diz uma palavra sobre como correu o dia.",
		Authors:         []string{userBruno},
		MinParticipants: ptr(3),
		MaxParticipants: ptr(30),
		DurationMin:     ptr(5),
		DurationMax:     ptr(15),
		// Left as a draft so the listing has something unpublished to filter.
		PublishState: "draft",
		Categories:   []string{catReflection, catCalm},
		Locations:    []string{locIndoor},
		Materials: []seedGameMaterial{
			{MaterialID: matPaper, QuantityPerParticipant: 1, Optional: true},
		},
		Blocks: []seedBlock{
			{
				ID:       "70000000-0000-7000-8000-000000000008",
				Type:     "paragraph",
				Content:  "Sentem-se em roda. No sentido dos ponteiros do relógio, cada pessoa diz uma palavra e nada mais.",
				Position: 0,
			},
		},
	},
}
