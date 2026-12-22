package api

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/Vidal322/activity-library/internal/store"
)

const apiPrefix = "/v1"

func (s *Server) routes() http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.ClientIPFromRemoteAddr)
	if s.config.TrustProxyHeaders {
		r.Use(middleware.ClientIPFromXFF())
	}
	r.Use(s.logRequests)
	r.Use(middleware.Recoverer)
	r.Use(s.cors)

	r.Use(middleware.Timeout(handlerTimeout))

	r.Get("/health", s.handleHealth)
	r.Get("/readyz", s.handleReadiness)
	r.Get("/uploads/*", s.handleServeUpload)

	r.Route(apiPrefix, func(r chi.Router) {
		r.With(s.limitByIP(s.signupLimiter)).Post("/users", s.handleCreateUser)
		r.With(s.limitByIP(s.invitationLimiter)).Post("/invitations/lookup", s.handleLookupInvitation)
		r.With(s.limitByIP(s.invitationLimiter)).Post("/invitations/accept", s.handleAcceptInvitation)
		r.Route("/auth", func(r chi.Router) {
			r.With(s.requireAuth).Get("/me", s.handleMe)
			r.With(s.requireAuth).Delete("/me", s.handleDeleteAccount)
			r.With(s.requireAuth).Put("/password", s.handleChangePassword)
			r.With(s.limitByIP(s.loginIPLimiter)).Post("/login", s.handleLogin)
			r.Post("/logout", s.handleLogout)
		})

		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth)
			r.Post("/joinrequests", s.handleCreateJoinRequest)

			r.Group(func(r chi.Router) {
				r.Use(s.requireMembership)
				r.Get("/games", s.handleGamesList)
				r.Post("/games", s.handleCreateDraft)
				r.Patch("/games/{id}", s.handleEditGame)
				r.Get("/games/{id}", s.handleGetGame)
				r.Put("/games/{id}/blocks", s.handleEditGameBlocks)
				r.Put("/games/{id}/categories", s.handleEditGameCategories)
				r.Put("/games/{id}/inspirations", s.handleEditGameInspirations)
				r.Put("/games/{id}/locations", s.handleEditGameLocations)
				r.Put("/games/{id}/materials", s.handleEditGameMaterials)
				r.With(s.limitByIP(s.uploadLimiter)).Post("/uploads", s.handleUpload)
				r.Post("/games/parse", s.handleParseGame)
				r.Post("/games/{id}/duplicate", s.handleDuplicateGame)
				r.Post("/games/{id}/variants", s.handleCreateVariant)
				r.Post("/games/{id}/publish", s.handlePublishGame)
				r.Post("/games/{id}/unpublish", s.handleUnpublishGame)
				r.Get("/categories", s.handleCategoriesList)
				r.Get("/locations", s.handleLocationsList)
				r.Get("/materials", s.handleMaterialsList)
				r.Post("/materials", s.handleCreateMaterial)
				r.Get("/users/{id}", s.handleGetUser)

				r.Group(func(r chi.Router) {
					r.Use(s.requireAdmin)

					r.Delete("/games/{id}", s.handleDeleteGame)
					r.Post("/invitations", s.handleCreateInvitation)
					r.Get("/invitations", s.handleListInvitations)
					r.Post("/invitations/{id}/revoke", s.handleRevokeInvitation)
					r.Get("/members", s.handleListMembers)
					r.Delete("/members/{id}", s.handleRemoveMember)
					r.Put("/members/{id}/role", s.handleSetMemberRole)
					r.Get("/joinrequests", s.handleListPendingJoinRequests)
					r.Post(
						"/joinrequests/{id}/accept",
						s.handleDecideJoinRequest(store.AcceptJoinRequest),
					)
					r.Post(
						"/joinrequests/{id}/reject",
						s.handleDecideJoinRequest(store.RejectJoinRequest),
					)
				})
			})
		})
	})

	return r
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("all good"))
}

func (s *Server) handleReadiness(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
	defer cancel()

	if err := s.pool.Ping(ctx); err != nil {
		loggerFrom(r.Context()).Error("Readiness check failed", "error", err)
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}

	w.Write([]byte("ready"))
}
