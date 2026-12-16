package api

import (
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
		s.writeStoreError(w, r, err)
		return
	}

	err = writeJSON(w, http.StatusOK, newUserDetail(user))
	if err != nil {
		loggerFrom(r.Context()).Error("Failed to write remove member response", "error", err)
	}
}

type setMemberRoleRequest struct {
	Role string `json:"role"`
}

func (s *Server) handleSetMemberRole(w http.ResponseWriter, r *http.Request) {
	memberID := chi.URLParam(r, "id")

	var parsed pgtype.UUID
	if err := parsed.Scan(memberID); err != nil {
		s.writeBadRequest(w, "malformed user id")
		return
	}

	var req setMemberRoleRequest
	if err := readJSON(w, r, &req); err != nil {
		s.writeBadRequest(w, err.Error())
		return
	}

	user, err := store.SetMemberRole(r.Context(), s.pool, memberID, req.Role)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}

	err = writeJSON(w, http.StatusOK, newUserDetail(user))
	if err != nil {
		loggerFrom(r.Context()).Error("Failed to write set member role response", "error", err)
	}
}

type memberDetail struct {
	userDetail
	Email string `json:"email"`
}

type memberList struct {
	Members []memberDetail `json:"members"`
}

func newMemberList(users []store.User) memberList {
	members := make([]memberDetail, 0, len(users))
	for _, u := range users {
		members = append(members, memberDetail{userDetail: newUserDetail(u), Email: u.Email})
	}
	return memberList{members}
}

func (s *Server) handleListMembers(w http.ResponseWriter, r *http.Request) {
	users, err := store.ListMembers(r.Context(), s.pool)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}

	err = writeJSON(w, http.StatusOK, newMemberList(users))
	if err != nil {
		loggerFrom(r.Context()).Error("Failed to write member list response", "error", err)
	}
}
