package api

import (
	"context"
	"fmt"
	"net/http"
	netmail "net/mail"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Vidal322/activity-library/internal/auth"
	"github.com/Vidal322/activity-library/internal/mail"
	"github.com/Vidal322/activity-library/internal/store"
)

// invitationDetail is what an admin sees for an invitation. The token hash is
// left out entirely: it is a lookup key, and nothing outside the store needs it.
type invitationDetail struct {
	ID         string     `json:"id"`
	Email      string     `json:"email"`
	InvitedBy  string     `json:"invited_by"`
	AcceptedBy *string    `json:"accepted_by"`
	RevokedBy  *string    `json:"revoked_by"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	AcceptedAt *time.Time `json:"accepted_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
}

type invitationList struct {
	Invitations []invitationDetail `json:"invitations"`
}

func newInvitationDetail(i store.Invitation) invitationDetail {
	return invitationDetail{
		ID:         i.ID,
		Email:      i.Email,
		InvitedBy:  i.InvitedBy,
		AcceptedBy: i.AcceptedBy,
		RevokedBy:  i.RevokedBy,
		CreatedAt:  i.CreatedAt,
		ExpiresAt:  i.ExpiresAt,
		AcceptedAt: i.AcceptedAt,
		RevokedAt:  i.RevokedAt,
	}
}

// createdInvitation carries the accept link only when the email could not be
// sent, so the admin can pass it on by hand.
type createdInvitation struct {
	invitationDetail
	EmailSent bool   `json:"email_sent"`
	AcceptURL string `json:"accept_url,omitempty"`
}

type createInvitationRequest struct {
	Email string `json:"email"`
}

func (req createInvitationRequest) validate() string {
	switch {
	case req.Email == "":
		return "email is required"

	case len(req.Email) > maxEmail:
		return fmt.Sprintf("email must not be longer than %d characters", maxEmail)
	}

	addr, err := netmail.ParseAddress(req.Email)
	if err != nil || addr.Address != req.Email {
		return "email is not a valid address"
	}

	return ""
}

func (s *Server) handleCreateInvitation(w http.ResponseWriter, r *http.Request) {
	invitedBy, ok := userIDFromContext(r.Context())
	if !ok {
		s.writeInternalError(w, r, "no user on an authenticated route", "path", r.URL.Path)
		return
	}

	var req createInvitationRequest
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

	token, err := auth.NewToken()
	if err != nil {
		s.writeInternalError(w, r, "Could not generate an invitation token", "error", err)
		return
	}

	invitation, err := store.CreateInvitation(
		r.Context(),
		s.pool,
		req.Email,
		invitedBy,
		auth.HashToken(token),
		time.Now().Add(s.config.Invitation.TTL),
	)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}

	acceptURL := s.invitationAcceptURL(token)
	resp := createdInvitation{
		invitationDetail: newInvitationDetail(invitation),
		EmailSent:        s.sendInvitation(r.Context(), invitation, acceptURL),
	}
	if !resp.EmailSent {
		resp.AcceptURL = acceptURL
	}

	err = writeJSON(w, http.StatusCreated, resp)
	if err != nil {
		loggerFrom(r.Context()).Error("Could not write invitation created response", "error", err)
		return
	}
}

// The token goes in the fragment, which browsers never send to a server, so it
// stays out of access logs and Referer headers.
func (s *Server) invitationAcceptURL(token string) string {
	return strings.TrimRight(s.config.AppBaseURL, "/") + "/invite#token=" + url.QueryEscape(token)
}

func (s *Server) sendInvitation(ctx context.Context, invitation store.Invitation, acceptURL string) bool {
	msg, err := mail.InvitationMessage(invitation.Email, acceptURL, invitation.ExpiresAt)
	if err == nil {
		err = s.mailer.Send(ctx, msg)
	}
	if err != nil {
		loggerFrom(ctx).Error("Could not send invitation email", "invitation_id", invitation.ID, "error", err)
		return false
	}

	return true
}

// invitationPreview is what the invitee sees before signing up.
type invitationPreview struct {
	Email     string    `json:"email"`
	ExpiresAt time.Time `json:"expires_at"`
}

type lookupInvitationRequest struct {
	Token string `json:"token"`
}

func (s *Server) handleLookupInvitation(w http.ResponseWriter, r *http.Request) {
	var req lookupInvitationRequest
	err := readJSON(w, r, &req)
	if err != nil {
		s.writeBadRequest(w, err.Error())
		return
	}

	if req.Token == "" {
		s.writeUnprocessable(w, "token is required")
		return
	}

	invitation, err := store.GetInvitationByTokenHash(
		r.Context(),
		s.pool,
		auth.HashToken(req.Token),
	)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}

	err = writeJSON(w, http.StatusOK, invitationPreview{
		Email:     invitation.Email,
		ExpiresAt: invitation.ExpiresAt,
	})
	if err != nil {
		loggerFrom(r.Context()).Error("Could not write invitation lookup response", "error", err)
	}
}

type acceptInvitationRequest struct {
	Token    string  `json:"token"`
	Name     string  `json:"name"`
	Password string  `json:"password"`
	Img      *string `json:"img"`
}

func (req acceptInvitationRequest) validate() string {
	switch {
	case req.Token == "", req.Name == "", req.Password == "":
		return "token, name and password are required"

	case utf8.RuneCountInString(req.Name) > maxName:
		return fmt.Sprintf("name must not be longer than %d characters", maxName)

	case utf8.RuneCountInString(req.Password) < minPassword:
		return fmt.Sprintf("password must be at least %d characters", minPassword)

	case len(req.Password) > maxPassword:
		return fmt.Sprintf("password must not be longer than %d characters", maxPassword)
	}

	return ""
}

func (s *Server) handleAcceptInvitation(w http.ResponseWriter, r *http.Request) {
	var req acceptInvitationRequest
	err := readJSON(w, r, &req)
	if err != nil {
		s.writeBadRequest(w, err.Error())
		return
	}

	req.Name = strings.TrimSpace(req.Name)

	msg := req.validate()
	if msg != "" {
		s.writeUnprocessable(w, msg)
		return
	}

	hash, err := auth.Hash(req.Password)
	if err != nil {
		s.writeInternalError(w, r, "Could not hash a password", "error", err)
		return
	}

	user, err := store.AcceptInvitation(
		r.Context(),
		s.pool,
		auth.HashToken(req.Token),
		req.Name,
		hash,
		req.Img,
	)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}

	w.Header().Set("Location", apiPrefix+"/users/"+user.ID)

	err = writeJSON(w, http.StatusCreated, newUserDetail(user))
	if err != nil {
		loggerFrom(r.Context()).Error("Could not write invitation accepted response", "error", err)
	}
}

func (s *Server) handleRevokeInvitation(w http.ResponseWriter, r *http.Request) {
	invitationID := chi.URLParam(r, "id")
	var parsed pgtype.UUID
	if err := parsed.Scan(invitationID); err != nil {
		s.writeBadRequest(w, "malformed invitation id")
		return
	}

	userID, ok := userIDFromContext(r.Context())
	if !ok {
		s.writeInternalError(w, r, "no user on an authenticated route", "path", r.URL.Path)
		return
	}

	inv, err := store.RevokeInvitation(r.Context(), s.pool, invitationID, userID)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}

	err = writeJSON(w, http.StatusOK, newInvitationDetail(inv))
	if err != nil {
		loggerFrom(r.Context()).Error("Could not write invitation revoked response", "error", err)
	}
}

func newInvitationsList(invitations []store.Invitation) invitationList {
	result := make([]invitationDetail, 0, len(invitations))
	for _, j := range invitations {
		result = append(result, newInvitationDetail(j))
	}
	return invitationList{result}
}

func (s *Server) handleListInvitations(w http.ResponseWriter, r *http.Request) {
	invitations, err := store.ListOpenInvitations(r.Context(), s.pool)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}
	result := newInvitationsList(invitations)

	err = writeJSON(w, http.StatusOK, result)
	if err != nil {
		loggerFrom(r.Context()).Error("Could not write list active invitations response", "error", err)
	}
}
