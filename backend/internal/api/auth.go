package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Vidal322/activity-library/internal/auth"
	"github.com/Vidal322/activity-library/internal/store"
)

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (req loginRequest) validate() string {
	switch {
	case req.Email == "", req.Password == "":
		return "email and password are required"

	case len(req.Email) > maxEmail:
		return fmt.Sprintf("email must not be longer than %d characters", maxEmail)

	case len(req.Password) > maxPassword:
		return fmt.Sprintf("password must not be longer than %d characters", maxPassword)
	}

	return ""
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	err := readJSON(w, r, &req)
	if err != nil {
		s.writeBadRequest(w, err.Error())
		return
	}

	req.Email = strings.TrimSpace(req.Email)

	msg := req.validate()
	if msg != "" {
		s.writeUnprocessable(w, msg)
		return
	}

	emailKey := strings.ToLower(req.Email)
	if ok, wait := s.loginEmailLimiter.Check(emailKey); !ok {
		s.writeRateLimited(w, r, wait, "limit", "email", "email", maskEmail(emailKey))
		return
	}

	user, err := store.GetUserByEmail(r.Context(), s.pool, req.Email)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			auth.VerifyDummy(req.Password)
			s.loginEmailLimiter.Allow(emailKey)
			s.writeUnauthorized(w, msgInvalidCredentials)
			return
		}
		s.writeStoreError(w, r, err)
		return
	}

	decision, err := auth.Verify(req.Password, user.PassHash)
	if err != nil {
		s.writeInternalError(
			w,
			r,
			"Stored password hash is unreadable",
			"user_id",
			user.ID,
			"error",
			err,
		)
		return
	}

	if !decision || !user.Active {
		s.loginEmailLimiter.Allow(emailKey)
		s.writeUnauthorized(w, msgInvalidCredentials)
		return
	}

	token, err := auth.NewToken()
	if err != nil {
		s.writeInternalError(w, r, "Could not generate a session token", "error", err)
		return
	}

	expiresAt := time.Now().Add(s.config.Session.TTL)
	_, err = store.CreateSession(
		r.Context(),
		s.pool,
		user.ID,
		auth.HashToken(token),
		expiresAt,
	)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}

	s.setSessionCookie(w, token)
	newUserDetails := newUserDetail(user)
	err = writeJSON(w, http.StatusOK, newUserDetails)
	if err != nil {
		loggerFrom(r.Context()).Error("Failed to write session created response", "error", err)
		return
	}
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil {
		s.writeUnauthorized(w, msgNotAuthenticated)
		return
	}
	token := c.Value
	tokenHash := auth.HashToken(token)
	err = store.DeleteSession(r.Context(), s.pool, tokenHash)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.clearSessionCookie(w)
			s.writeUnauthorized(w, msgNotAuthenticated)
			return
		}
		s.writeStoreError(w, r, err)
		return
	}

	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		s.writeInternalError(w, r, "no user on an authenticated route", "path", r.URL.Path)
		return
	}

	user, err := store.GetUserByID(r.Context(), s.pool, userID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.clearSessionCookie(w)
			s.writeUnauthorized(w, msgNotAuthenticated)
			return
		}
		s.writeStoreError(w, r, err)
		return
	}

	if !user.Active {
		s.clearSessionCookie(w)
		s.writeUnauthorized(w, msgNotAuthenticated)
		return
	}

	err = writeJSON(w, http.StatusOK, newUserDetail(user))
	if err != nil {
		loggerFrom(r.Context()).Error("could not write handleMe response", "error", err)
		return
	}
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (req changePasswordRequest) validate() string {
	switch {
	case req.CurrentPassword == "", req.NewPassword == "":
		return "current_password and new_password are required"

	case len(req.CurrentPassword) > maxPassword:
		return fmt.Sprintf("password must not be longer than %d characters", maxPassword)

	case utf8.RuneCountInString(req.NewPassword) < minPassword:
		return fmt.Sprintf("password must be at least %d characters", minPassword)

	case len(req.NewPassword) > maxPassword:
		return fmt.Sprintf("password must not be longer than %d characters", maxPassword)
	}

	return ""
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		s.writeInternalError(w, r, "no user on an authenticated route", "path", r.URL.Path)
		return
	}

	var req changePasswordRequest
	if err := readJSON(w, r, &req); err != nil {
		s.writeBadRequest(w, err.Error())
		return
	}

	if msg := req.validate(); msg != "" {
		s.writeUnprocessable(w, msg)
		return
	}

	user, err := store.GetUserByID(r.Context(), s.pool, userID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.clearSessionCookie(w)
			s.writeUnauthorized(w, msgNotAuthenticated)
			return
		}
		s.writeStoreError(w, r, err)
		return
	}
	if !user.Active {
		s.clearSessionCookie(w)
		s.writeUnauthorized(w, msgNotAuthenticated)
		return
	}

	matches, err := auth.Verify(req.CurrentPassword, user.PassHash)
	if err != nil {
		s.writeInternalError(w, r, "Stored password hash is unreadable", "user_id", user.ID, "error", err)
		return
	}
	if !matches {
		s.writeForbidden(w, msgWrongPassword)
		return
	}

	hash, err := auth.Hash(req.NewPassword)
	if err != nil {
		s.writeInternalError(w, r, "Could not hash a password", "error", err)
		return
	}

	if err := store.ChangePassword(r.Context(), s.pool, user.ID, hash); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.clearSessionCookie(w)
			s.writeUnauthorized(w, msgNotAuthenticated)
			return
		}
		s.writeStoreError(w, r, err)
		return
	}

	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		s.writeInternalError(w, r, "no user on an authenticated route", "path", r.URL.Path)
		return
	}

	if err := store.DeleteAccount(r.Context(), s.pool, userID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.clearSessionCookie(w)
			s.writeUnauthorized(w, msgNotAuthenticated)
			return
		}
		s.writeStoreError(w, r, err)
		return
	}

	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}
