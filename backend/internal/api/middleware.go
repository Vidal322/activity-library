package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/Vidal322/activity-library/internal/auth"
	"github.com/Vidal322/activity-library/internal/store"
)

type ctxKey int

const (
	userIDKey ctxKey = iota
	loggerKey
)

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookieName)
		if err != nil {
			s.writeUnauthorized(w, msgNotAuthenticated)
			return
		}

		tokenHash := auth.HashToken(c.Value)

		session, err := store.GetSession(r.Context(), s.pool, tokenHash)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				s.clearSessionCookie(w)
				s.writeUnauthorized(w, msgNotAuthenticated)
				return
			}
			s.writeStoreError(w, r, err)
			return
		}

		ctx := context.WithValue(r.Context(), userIDKey, session.UserID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) requireMembership(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := userIDFromContext(r.Context())
		if !ok {
			s.writeInternalError(
				w,
				r,
				"requireMembership without requireAuth",
				"path",
				r.URL.Path,
			)
			return
		}
		user, err := store.GetUserByID(r.Context(), s.pool, userID)
		if err != nil {
			s.writeStoreError(w, r, err)
			return
		}
		if !user.Active {
			s.clearSessionCookie(w)
			s.writeUnauthorized(w, msgNotAuthenticated)
			return
		}

		if user.Role != "member" && user.Role != "admin" {
			s.writeForbidden(w, msgNotMember)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := userIDFromContext(r.Context())
		if !ok {
			s.writeInternalError(w, r, "requireAdmin without requireAuth", "path", r.URL.Path)
			return
		}

		user, err := store.GetUserByID(r.Context(), s.pool, userID)
		if err != nil {
			s.writeStoreError(w, r, err)
			return
		}

		if user.Role != "admin" {
			s.writeForbidden(w, msgNotAdmin)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func userIDFromContext(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(userIDKey).(string)
	return id, ok
}
