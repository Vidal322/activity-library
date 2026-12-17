package api

import (
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/Vidal322/activity-library/internal/store"
)

type category struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	DisplayOrder int32  `json:"display_order"`
}

type categoryFamily struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	DisplayOrder int32      `json:"display_order"`
	Categories   []category `json:"categories"`
}

// categoriesResponse wraps the tree in an object
type categoriesResponse struct {
	Families []categoryFamily `json:"families"`
}

func newCategoriesResponse(families []store.CategoryFamily) categoriesResponse {
	out := make([]categoryFamily, 0, len(families))

	for _, f := range families {
		categories := make([]category, 0, len(f.Categories))
		for _, c := range f.Categories {
			categories = append(categories, category{
				ID:           c.ID,
				Name:         c.Name,
				Description:  c.Description,
				DisplayOrder: c.DisplayOrder,
			})
		}

		out = append(out, categoryFamily{
			ID:           f.ID,
			Name:         f.Name,
			DisplayOrder: f.DisplayOrder,
			Categories:   categories,
		})
	}

	return categoriesResponse{Families: out}
}

func (s *Server) handleCategoriesList(w http.ResponseWriter, r *http.Request) {
	families, err := store.ListCategories(r.Context(), s.pool)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}

	if err := writeJSON(w, http.StatusOK, newCategoriesResponse(families)); err != nil {
		loggerFrom(r.Context()).Error("Failed to write categories list response", "error", err)
	}
}

type location struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type locationsResponse struct {
	Locations []location `json:"locations"`
}

func newLocationsResponse(locations []store.Location) locationsResponse {
	out := make([]location, 0, len(locations))

	for _, l := range locations {
		out = append(out, location{ID: l.ID, Name: l.Name})
	}

	return locationsResponse{Locations: out}
}

func (s *Server) handleLocationsList(w http.ResponseWriter, r *http.Request) {
	locations, err := store.ListLocations(r.Context(), s.pool)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}

	if err := writeJSON(w, http.StatusOK, newLocationsResponse(locations)); err != nil {
		loggerFrom(r.Context()).Error("Failed to write locations list response", "error", err)
	}
}

type material struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type materialsResponse struct {
	Materials []material `json:"materials"`
}

func newMaterialsResponse(materials []store.Material) materialsResponse {
	out := make([]material, 0, len(materials))
	for _, m := range materials {
		out = append(out, material{ID: m.ID, Name: m.Name, Description: m.Description})
	}
	return materialsResponse{Materials: out}
}

func (s *Server) handleMaterialsList(w http.ResponseWriter, r *http.Request) {
	materials, err := store.ListMaterials(r.Context(), s.pool)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}

	if err := writeJSON(w, http.StatusOK, newMaterialsResponse(materials)); err != nil {
		loggerFrom(r.Context()).Error("Failed to write materials list response", "error", err)
	}
}

type createMaterialRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

const maxMaterialName = 200

func (req createMaterialRequest) validate() string {
	switch {
	case req.Name == "":
		return "name is required"

	case utf8.RuneCountInString(req.Name) > maxMaterialName:
		return fmt.Sprintf("name must not be longer than %d characters", maxMaterialName)
	}

	return ""
}

func (s *Server) handleCreateMaterial(w http.ResponseWriter, r *http.Request) {
	var req createMaterialRequest
	if err := readJSON(w, r, &req); err != nil {
		s.writeBadRequest(w, err.Error())
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)

	if msg := req.validate(); msg != "" {
		s.writeUnprocessable(w, msg)
		return
	}

	created, err := store.CreateMaterial(r.Context(), s.pool, req.Name, req.Description)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}

	body := material{ID: created.ID, Name: created.Name, Description: created.Description}

	if err := writeJSON(w, http.StatusCreated, body); err != nil {
		loggerFrom(r.Context()).Error("Failed to write create material response", "error", err)
	}
}
