package parse

import (
	"reflect"
	"testing"
)

func ip(n int) *int { return &n }

func TestTextTitleAndDescription(t *testing.T) {
	got := Text("\n\n  Jogo do Lenço  \nUm jogo de velocidade entre duas equipas.\n\n1. Formem duas filas.\n2. Chamem um número.")

	if got.Title != "Jogo do Lenço" {
		t.Errorf("title = %q", got.Title)
	}
	if got.Description != "Um jogo de velocidade entre duas equipas." {
		t.Errorf("description = %q", got.Description)
	}
	want := []Block{{"steps", "Formem duas filas.\nChamem um número."}}
	if !reflect.DeepEqual(got.Blocks, want) {
		t.Errorf("blocks = %+v, want %+v", got.Blocks, want)
	}
}

func TestTextEmpty(t *testing.T) {
	for _, in := range []string{"", "  \n \n"} {
		got := Text(in)
		if got.Title != "" || len(got.Blocks) != 0 || got.Materials == nil || got.Blocks == nil {
			t.Errorf("Text(%q) = %+v", in, got)
		}
	}
}

func TestTextDuration(t *testing.T) {
	for name, tc := range map[string]struct {
		in       string
		min, max *int
	}{
		"single":        {"Jogo\nDuração: 15 min", ip(15), ip(15)},
		"range":         {"Jogo\n10-20 minutos", ip(10), ip(20)},
		"en dash":       {"Jogo\n15–30 min", ip(15), ip(30)},
		"a":             {"Jogo\n10 a 20 min", ip(10), ip(20)},
		"inside a line": {"Jogo\nUm jogo de 15 min para todos.", ip(15), ip(15)},
		"none":          {"Jogo\nSem tempos.", nil, nil},
		"first wins":    {"Jogo\n10 min\n30 min", ip(10), ip(10)},
	} {
		t.Run(name, func(t *testing.T) {
			got := Text(tc.in)
			if !reflect.DeepEqual(got.DurationMin, tc.min) || !reflect.DeepEqual(got.DurationMax, tc.max) {
				t.Errorf("duration = %v-%v, want %v-%v",
					deref(got.DurationMin), deref(got.DurationMax), deref(tc.min), deref(tc.max))
			}
		})
	}
}

func deref(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestTextGroup(t *testing.T) {
	for name, tc := range map[string]struct {
		in       string
		min, max *int
	}{
		"children":     {"Jogo\n8-30 crianças", ip(8), ip(30)},
		"participants": {"Jogo\nParticipantes: 6 a 20 participantes", ip(6), ip(20)},
		"players":      {"Jogo\n10–12 jogadores", ip(10), ip(12)},
		"single":       {"Jogo\n12 crianças", ip(12), ip(12)},
		"none":         {"Jogo\nPara todos.", nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			got := Text(tc.in)
			if !reflect.DeepEqual(got.MinParticipants, tc.min) || !reflect.DeepEqual(got.MaxParticipants, tc.max) {
				t.Errorf("group = %v-%v, want %v-%v",
					deref(got.MinParticipants), deref(got.MaxParticipants), deref(tc.min), deref(tc.max))
			}
		})
	}
}

func TestTextMetadataLineIsConsumedButProseIsKept(t *testing.T) {
	got := Text("Jogo\nDuração: 15 min | Grupo: 8-30 crianças\nCorram durante 10 minutos sem parar.")

	if got.Description != "Corram durante 10 minutos sem parar." {
		t.Errorf("description = %q", got.Description)
	}
	if len(got.Blocks) != 0 {
		t.Errorf("blocks = %+v, want none", got.Blocks)
	}
	if *got.DurationMin != 15 || *got.MaxParticipants != 30 {
		t.Errorf("spine = %v %v", deref(got.DurationMin), deref(got.MaxParticipants))
	}
}

func TestTextMaterials(t *testing.T) {
	got := Text("Jogo\nMateriais: 4 cordas, giz, uma venda por criança, um apito se houver, duas bolas (opcional), cones por cada participante")

	want := []Material{
		{Name: "cordas", QuantityBase: 4},
		{Name: "giz", QuantityBase: 1},
		{Name: "venda", QuantityPerParticipant: 1},
		{Name: "apito", QuantityBase: 1, Optional: true},
		{Name: "bolas", QuantityBase: 2, Optional: true},
		{Name: "cones", QuantityPerParticipant: 1},
	}
	if !reflect.DeepEqual(got.Materials, want) {
		t.Errorf("materials = %+v\nwant %+v", got.Materials, want)
	}
	if len(got.Blocks) != 0 || got.Description != "" {
		t.Errorf("materials line leaked into the body: %+v / %q", got.Blocks, got.Description)
	}
}

func TestTextMaterialsLabelVariants(t *testing.T) {
	for _, in := range []string{"Jogo\nMaterial: giz", "Jogo\nmateriais: giz", "Jogo\nMATERIAIS : giz"} {
		got := Text(in)
		if len(got.Materials) != 1 || got.Materials[0].Name != "giz" {
			t.Errorf("Text(%q).Materials = %+v", in, got.Materials)
		}
	}
}

func TestTextBlocks(t *testing.T) {
	in := `Jogo
Intro do jogo.

# Preparação
- Marcar o campo
• Dividir equipas

1. Formar filas
2) Chamar um número
3. Correr

! Cuidado com o chão molhado
Nota: parar se chover

Primeira linha
segunda linha

Outro parágrafo`

	got := Text(in)

	if got.Description != "Intro do jogo." {
		t.Errorf("description = %q", got.Description)
	}

	want := []Block{
		{"heading", "Preparação"},
		{"bullet_points", "Marcar o campo\nDividir equipas"},
		{"steps", "Formar filas\nChamar um número\nCorrer"},
		{"note", "Cuidado com o chão molhado"},
		{"note", "parar se chover"},
		{"paragraph", "Primeira linha\nsegunda linha"},
		{"paragraph", "Outro parágrafo"},
	}
	if !reflect.DeepEqual(got.Blocks, want) {
		t.Errorf("blocks = %+v\nwant %+v", got.Blocks, want)
	}
}

func TestTextHeadingTitle(t *testing.T) {
	if got := Text("# Jogo da Corda\ntexto").Title; got != "Jogo da Corda" {
		t.Errorf("title = %q", got)
	}
}

func TestMatchMaterial(t *testing.T) {
	known := []KnownMaterial{{"1", "Corda"}, {"2", "Giz"}, {"3", "Venda"}}

	for name, want := range map[string]string{
		"corda": "1", "CORDAS": "1", " giz ": "2", "vendas": "3", "apito": "",
	} {
		got := MatchMaterial(name, known)
		switch {
		case want == "" && got != nil:
			t.Errorf("%q matched %s", name, *got)
		case want != "" && (got == nil || *got != want):
			t.Errorf("%q = %v, want %s", name, got, want)
		}
	}
}
