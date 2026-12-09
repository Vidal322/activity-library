package api

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Vidal322/activity-library/internal/store"
)

func (s *Server) handleRemoveMember(w http.ResponseWriter, r *http.Request) {
	memberID := chi.URLParam(r, "id")

	var parsed pgtype.UUID
	if err := parsed.Scan(memberID); err != nil {
		s.writeBadRequest(w, "malformed user id")
		return
	}

	user, err := store.RemoveMember(r.Context(), s.pool, memberID)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}

	err = writeJSON(w, http.StatusOK, newUserDetail(user))
	if err != nil {
		slog.Error("Failed to write remove member response", "error", err)
	}
}
