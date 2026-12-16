package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func postParse(t *testing.T, baseURL, body string) (int, []byte) {
	t.Helper()

	res, err := authedPost(t, baseURL+"/v1/games/parse", body)
	if err != nil {
		t.Fatalf("POST parse: %v", err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("could not read the response body: %v", err)
	}

	return res.StatusCode, raw
}

func TestHandleParseGameBuildsAProposalAndMatchesMaterials(t *testing.T) {
	srv, pool := newAuthedTestServer(t)
	insertMaterial(t, testContext(t), pool, gameMaterial{ID: testMaterialRope, Name: "Corda"})

	text := "Jogo do Lenço\nDuas equipas disputam um lenço.\n10-20 minutos | 8-30 crianças\n" +
		"Materiais: 4 cordas, giz, uma venda por criança, um apito se houver\n\n" +
		"1. Formar filas\n2. Chamar um número\n\n- Cuidado com o chão\n\n! Parar se chover"

	body, _ := json.Marshal(map[string]string{"text": text})

	status, raw := postParse(t, srv.URL, string(body))
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, raw)
	}

	var got parseGameResponse
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("could not decode: %v", err)
	}

	if got.Title != "Jogo do Lenço" || got.Description != "Duas equipas disputam um lenço." {
		t.Errorf("title = %q, description = %q", got.Title, got.Description)
	}
	assertInt32Ptr(t, "duration_min", intTo32(got.DurationMin), ptr(int32(10)))
	assertInt32Ptr(t, "duration_max", intTo32(got.DurationMax), ptr(int32(20)))
	assertInt32Ptr(t, "min_participants", intTo32(got.MinParticipants), ptr(int32(8)))
	assertInt32Ptr(t, "max_participants", intTo32(got.MaxParticipants), ptr(int32(30)))

	if len(got.Materials) != 4 {
		t.Fatalf("materials = %+v", got.Materials)
	}
	assertStringPtr(t, "cordas material_id", got.Materials[0].MaterialID, ptr(testMaterialRope))
	if got.Materials[0].QuantityBase != 4 || got.Materials[1].MaterialID != nil ||
		got.Materials[2].QuantityPerParticipant != 1 || !got.Materials[3].Optional {
		t.Errorf("materials = %+v", got.Materials)
	}

	wantTypes := []string{"steps", "bullet_points", "note"}
	if len(got.Blocks) != len(wantTypes) {
		t.Fatalf("blocks = %+v", got.Blocks)
	}
	for i, ty := range wantTypes {
		if got.Blocks[i].Type != ty {
			t.Errorf("blocks[%d].type = %q, want %q", i, got.Blocks[i].Type, ty)
		}
	}
	if got.Blocks[0].Content != "Formar filas\nChamar um número" {
		t.Errorf("steps content = %q", got.Blocks[0].Content)
	}
}

func intTo32(p *int) *int32 {
	if p == nil {
		return nil
	}
	v := int32(*p)
	return &v
}

func TestHandleParseGameEmptyArraysAndNulls(t *testing.T) {
	srv, _ := newAuthedTestServer(t)

	status, raw := postParse(t, srv.URL, `{"text": "So um titulo"}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d (body %s)", status, raw)
	}

	var got map[string]json.RawMessage
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"materials", "blocks"} {
		if string(got[key]) != "[]" {
			t.Errorf("%s = %s, want []", key, got[key])
		}
	}
	for _, key := range []string{"duration_min", "duration_max", "min_participants", "max_participants"} {
		if string(got[key]) != "null" {
			t.Errorf("%s = %s, want null", key, got[key])
		}
	}
}

func TestHandleParseGameValidation(t *testing.T) {
	srv, _ := newAuthedTestServer(t)

	for name, tc := range map[string]struct {
		body string
		want int
	}{
		"empty text":    {`{"text": ""}`, http.StatusUnprocessableEntity},
		"blank text":    {`{"text": " \n "}`, http.StatusUnprocessableEntity},
		"missing":       {`{}`, http.StatusUnprocessableEntity},
		"too long":      {`{"text": "` + strings.Repeat("a", maxParseText+1) + `"}`, http.StatusUnprocessableEntity},
		"unknown field": {`{"text": "x", "y": 1}`, http.StatusBadRequest},
		"malformed":     {`{"text":`, http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			if status, raw := postParse(t, srv.URL, tc.body); status != tc.want {
				t.Errorf("status = %d, want %d (body %s)", status, tc.want, raw)
			}
		})
	}
}

func TestHandleParseGameRequiresLogin(t *testing.T) {
	srv, _ := newTestServer(t)

	res, err := http.Post(srv.URL+"/v1/games/parse", "application/json", strings.NewReader(`{"text":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", res.StatusCode)
	}
}
