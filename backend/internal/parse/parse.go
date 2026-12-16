package parse

import (
	"regexp"
	"strconv"
	"strings"
)

type Material struct {
	Name                   string
	QuantityBase           int
	QuantityPerParticipant int
	Optional               bool
}

type Block struct {
	Type    string
	Content string
}

type Proposal struct {
	Title           string
	Description     string
	DurationMin     *int
	DurationMax     *int
	MinParticipants *int
	MaxParticipants *int
	Materials       []Material
	Blocks          []Block
}

const (
	blockParagraph = "paragraph"
	blockSteps     = "steps"
	blockBullets   = "bullet_points"
	blockHeading   = "heading"
	blockNote      = "note"
)

var (
	rangeSep = `\s*(?:-|–|—|a|até|ate)\s*`

	durationRangeRe  = regexp.MustCompile(`(?i)(\d+)` + rangeSep + `(\d+)\s*(?:min\b|mins\b|minutos?\b)`)
	durationSingleRe = regexp.MustCompile(`(?i)(\d+)\s*(?:min\b|mins\b|minutos?\b)`)

	groupWords       = `(?:crian[cç]as?|participantes?|jogadores?|pessoas?|mi[uú]dos?|jovens|elementos)`
	groupRangeRe     = regexp.MustCompile(`(?i)(\d+)` + rangeSep + `(\d+)\s*` + groupWords)
	groupSingleRe    = regexp.MustCompile(`(?i)(\d+)\s*` + groupWords)
	metadataLabelRe  = regexp.MustCompile(`(?i)\b(?:dura[cç][aã]o|tempo|participantes|grupo|jogadores|dimens[aã]o)\s*:?`)
	metadataLeftover = regexp.MustCompile(`[\s,;:.·|/()+-]`)

	materialsLineRe = regexp.MustCompile(`(?i)^materia(?:l|is)\s*:\s*(.*)$`)
	optionalRe      = regexp.MustCompile(`(?i)\(?\b(?:se houver|se tiveres|se tiver|se existir|opcional)\b\)?`)
	perParticipant  = regexp.MustCompile(`(?i)\bpor\s+(?:cada\s+)?(?:crian[cç]a|participante|jogador|pessoa|aluno|elemento)s?\b|\bcada\b|\bpor\s+cabe[cç]a\b`)
	leadingNumberRe = regexp.MustCompile(`^(\d+)\s+`)

	stepRe    = regexp.MustCompile(`^\d+\s*[.)]\s*(.*)$`)
	bulletRe  = regexp.MustCompile(`^[-•*]\s+(.*)$`)
	headingRe = regexp.MustCompile(`^#+\s*(.*)$`)
	noteRe    = regexp.MustCompile(`(?i)^(?:!\s*|nota\s*:\s*)(.*)$`)
)

var numberWords = map[string]int{
	"um": 1, "uma": 1, "dois": 2, "duas": 2, "três": 3, "tres": 3,
	"quatro": 4, "cinco": 5, "seis": 6, "sete": 7, "oito": 8, "nove": 9, "dez": 10,
}

func Text(text string) Proposal {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")

	var p Proposal
	p.Materials = []Material{}
	p.Blocks = []Block{}

	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	if start == len(lines) {
		return p
	}

	p.Title = strings.TrimSpace(headingPrefix(strings.TrimSpace(lines[start])))
	body := lines[start+1:]

	var group *Block
	flush := func() {
		if group != nil {
			p.Blocks = append(p.Blocks, *group)
			group = nil
		}
	}
	add := func(kind, content string) {
		if group != nil && group.Type == kind && groupable(kind) {
			group.Content += "\n" + content
			return
		}
		flush()
		group = &Block{Type: kind, Content: content}
	}

	for _, raw := range body {
		line := strings.TrimSpace(raw)

		if line == "" {
			flush()
			continue
		}

		if m := materialsLineRe.FindStringSubmatch(line); m != nil {
			flush()
			p.Materials = append(p.Materials, parseMaterials(m[1])...)
			continue
		}

		structured := isStructured(line)
		consumed := extractSpine(&p, line)
		if consumed && !structured {
			flush()
			continue
		}

		switch {
		case stepRe.MatchString(line):
			add(blockSteps, strings.TrimSpace(stepRe.FindStringSubmatch(line)[1]))
		case bulletRe.MatchString(line):
			add(blockBullets, strings.TrimSpace(bulletRe.FindStringSubmatch(line)[1]))
		case headingRe.MatchString(line):
			flush()
			p.Blocks = append(p.Blocks, Block{blockHeading, strings.TrimSpace(headingRe.FindStringSubmatch(line)[1])})
		case noteRe.MatchString(line):
			flush()
			p.Blocks = append(p.Blocks, Block{blockNote, strings.TrimSpace(noteRe.FindStringSubmatch(line)[1])})
		default:
			add(blockParagraph, line)
		}
	}
	flush()

	if len(p.Blocks) > 0 && p.Blocks[0].Type == blockParagraph {
		p.Description = p.Blocks[0].Content
		p.Blocks = p.Blocks[1:]
	}

	return p
}

func groupable(kind string) bool {
	return kind == blockSteps || kind == blockBullets || kind == blockParagraph
}

func isStructured(line string) bool {
	return stepRe.MatchString(line) || bulletRe.MatchString(line) ||
		headingRe.MatchString(line) || noteRe.MatchString(line)
}

func headingPrefix(line string) string {
	if m := headingRe.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	return line
}

// extractSpine fills the first duration and group found, and reports whether
// the line says nothing else, so it can be dropped from the body.
func extractSpine(p *Proposal, line string) bool {
	rest := line
	found := false

	if p.DurationMin == nil {
		if m := durationRangeRe.FindStringSubmatch(rest); m != nil {
			p.DurationMin, p.DurationMax = atoi(m[1]), atoi(m[2])
			rest = strings.Replace(rest, m[0], "", 1)
			found = true
		} else if m := durationSingleRe.FindStringSubmatch(rest); m != nil {
			p.DurationMin, p.DurationMax = atoi(m[1]), atoi(m[1])
			rest = strings.Replace(rest, m[0], "", 1)
			found = true
		}
	}

	if p.MinParticipants == nil {
		if m := groupRangeRe.FindStringSubmatch(rest); m != nil {
			p.MinParticipants, p.MaxParticipants = atoi(m[1]), atoi(m[2])
			rest = strings.Replace(rest, m[0], "", 1)
			found = true
		} else if m := groupSingleRe.FindStringSubmatch(rest); m != nil {
			p.MinParticipants, p.MaxParticipants = atoi(m[1]), atoi(m[1])
			rest = strings.Replace(rest, m[0], "", 1)
			found = true
		}
	}

	if !found {
		return false
	}

	rest = metadataLabelRe.ReplaceAllString(rest, "")
	rest = metadataLeftover.ReplaceAllString(rest, "")

	return rest == ""
}

func atoi(s string) *int {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return nil
	}
	return &n
}

func parseMaterials(list string) []Material {
	var out []Material

	for _, item := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ';' }) {
		if m, ok := parseMaterial(item); ok {
			out = append(out, m)
		}
	}

	return out
}

func parseMaterial(item string) (Material, bool) {
	item = strings.TrimSpace(item)
	var m Material

	if optionalRe.MatchString(item) {
		m.Optional = true
		item = optionalRe.ReplaceAllString(item, "")
	}

	perParticipantItem := false
	if perParticipant.MatchString(item) {
		perParticipantItem = true
		item = perParticipant.ReplaceAllString(item, "")
	}

	item = strings.TrimSpace(strings.Trim(item, "().-–"))
	qty := 1

	if m := leadingNumberRe.FindStringSubmatch(item); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			qty = n
		}
		item = strings.TrimSpace(item[len(m[0]):])
	} else if first, rest, ok := strings.Cut(item, " "); ok {
		if n, isWord := numberWords[strings.ToLower(first)]; isWord {
			qty = n
			item = strings.TrimSpace(rest)
		}
	}

	item = strings.TrimSpace(strings.TrimPrefix(item, "de "))
	if item == "" {
		return Material{}, false
	}

	m.Name = item
	if perParticipantItem {
		m.QuantityPerParticipant = qty
	} else {
		m.QuantityBase = qty
	}

	return m, true
}

type KnownMaterial struct {
	ID   string
	Name string
}

func MatchMaterial(name string, known []KnownMaterial) *string {
	want := fold(name)
	for _, k := range known {
		if fold(k.Name) == want {
			id := k.ID
			return &id
		}
	}

	return nil
}

func fold(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) > 3 {
		s = strings.TrimSuffix(s, "s")
	}
	return s
}
