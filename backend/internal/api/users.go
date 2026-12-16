package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Vidal322/activity-library/internal/account"
	"github.com/Vidal322/activity-library/internal/auth"
	"github.com/Vidal322/activity-library/internal/store"
)

type userDetail struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Img       *string   `json:"img"`
	Role      string    `json:"role"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func newUserDetail(u store.User) userDetail {
	return userDetail{
		ID:        u.ID,
		Name:      u.Name,
		Img:       u.Img,
		Role:      u.Role,
		Active:    u.Active,
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	}
}

func (s *Server) handleGetUser(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "id")

	var parsed pgtype.UUID
	if err := parsed.Scan(userID); err != nil {
		s.writeBadRequest(w, "malformed user id")
		return
	}

	user, err := store.GetUserByID(r.Context(), s.pool, userID)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}

	err = writeJSON(w, http.StatusOK, newUserDetail(user))
	if err != nil {
		loggerFrom(r.Context()).Error("Failed to write get user response", "error", err)
	}
}

type createUserRequest struct {
	Name     string  `json:"name"`
	Email    string  `json:"email"`
	Password string  `json:"password"`
	Img      *string `json:"img"`
}

const (
	maxName     = account.MaxName
	maxEmail    = account.MaxEmail
	minPassword = account.MinPassword
	maxPassword = account.MaxPassword
)

func (req createUserRequest) validate() string {
	return account.ValidateSignup(req.Name, req.Email, req.Password)
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	err := readJSON(w, r, &req)
	if err != nil {
		s.writeBadRequest(w, err.Error())
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Email = strings.TrimSpace(req.Email)

	if msg := req.validate(); msg != "" {
		s.writeUnprocessable(w, msg)
		return
	}

	hash, err := auth.Hash(req.Password)
	if err != nil {
		loggerFrom(r.Context()).Error("Could not hash a password", "error", err)
		err = writeErrorJSON(w, http.StatusInternalServerError, "internal server error")
		if err != nil {
			loggerFrom(r.Context()).Error("Failed to write create user response", "error", err)
		}
		return
	}

	user, err := store.CreateUser(r.Context(), s.pool, req.Name, req.Email, hash, req.Img)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}

	w.Header().Set("Location", apiPrefix+"/users/"+user.ID)

	err = writeJSON(w, http.StatusCreated, newUserDetail(user))
	if err != nil {
		loggerFrom(r.Context()).Error("Failed to write create user response", "error", err)
		return
	}
}
