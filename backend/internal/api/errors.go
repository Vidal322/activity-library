package api

import (
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Vidal322/activity-library/internal/store"
)

const (
	msgInvalidCredentials = "invalid email or password"
	msgNotAuthenticated   = "authentication required"
	msgForbidden          = "you did not write this game"
	msgInternalError      = "internal server error"
	msgIncompleteDraft    = "this draft is not ready to publish"
	msgNotAdmin           = "you need admin permissions"
	msgNotMember          = "you must be a member of the organization"
	msgWrongPassword      = "current password is incorrect"
	msgTooManyRequests    = "too many attempts, try again later"
	msgUploadMissing      = "attach an image in the file field"
	msgUploadType         = "only JPEG, PNG and WebP images are accepted"
	msgUploadTooLarge     = "the image is too large"
)

var conflictMessages = map[string]string{
	"users_email_key":                      "that email is already registered",
	"category_families_name_key":           "a family with that name already exists",
	"categories_family_name_key":           "a category with that name already exists in this family",
	"locations_name_key":                   "a location with that name already exists",
	"materials_name_key":                   "a material with that name already exists",
	"materials_name_lower_key":             "a material with that name already exists",
	"blocks_game_position_key":             "another block already occupies that position",
	"game_authors_pkey":                    "that user is already an author of this game",
	"game_categories_pkey":                 "that category is already on this game",
	"game_locations_pkey":                  "that location is already on this game",
	"game_materials_pkey":                  "that material is already on this game",
	"game_inspirations_pkey":               "that game is already listed as an inspiration",
	"invitations_pending_email_key":        "that email already has an open invitation",
	"join_requests_pending":                "you already have a pending join request",
	"join_requests_requester_not_outsider": "you are already a member of the organization",
	"invitations_email_is_user":            "that email already belongs to a member",
	"users_last_admin":                     "the organization must keep at least one admin",
	"users_not_member":                     "that account is not a member of the organization",
	"users_role_unchanged":                 "that account already has that role",
}

var invalidMessages = map[string]string{
	"users_name_check":                            "name must not be empty",
	"users_member_role":                           "role must be member or admin",
	"users_email_check":                           "email must not be empty",
	"category_families_name_check":                "name must not be empty",
	"categories_name_check":                       "name must not be empty",
	"locations_name_check":                        "name must not be empty",
	"materials_name_check":                        "name must not be empty",
	"games_title_check":                           "title must not be empty",
	"games_min_participants_check":                "minimum participants must be greater than zero",
	"games_max_participants_check":                "maximum participants must be greater than zero",
	"games_duration_min_check":                    "minimum duration must be greater than zero",
	"games_duration_max_check":                    "maximum duration must be greater than zero",
	"games_participants_range":                    "minimum participants must not exceed maximum participants",
	"games_duration_range":                        "minimum duration must not exceed maximum duration",
	"games_participants_band_whole":               "set both minimum and maximum participants, or neither",
	"games_duration_band_whole":                   "set both minimum and maximum duration, or neither",
	"games_non_variant_complete":                  "participants and duration are required unless the game is a variant",
	"games_publish_state_check":                   "publish state must be draft or published",
	"blocks_type_check":                           "unknown block type",
	"blocks_position_check":                       "position must not be negative",
	"game_materials_quantity_positive":            "a material requirement must resolve to at least one item",
	"game_materials_per_participant_non_negative": "quantity per participant must not be negative",
	"game_materials_game_no_materials_check":      "this game is marked as needing no materials",
	"game_inspirations_not_self":                  "a game cannot inspire itself",
	"games_author_required":                       "a game must have at least one author",

	"game_authors_user_id_fkey":             "unknown author",
	"games_original_not_variant_fkey":       "the original game does not exist, is itself a variant, or is not published",
	"categories_family_id_fkey":             "unknown category family",
	"blocks_game_id_fkey":                   "unknown game",
	"game_categories_game_id_fkey":          "unknown game",
	"game_categories_category_id_fkey":      "unknown category",
	"game_locations_game_id_fkey":           "unknown game",
	"game_locations_location_id_fkey":       "unknown location",
	"game_inspirations_game_id_fkey":        "unknown game",
	"game_inspirations_inspiration_id_fkey": "unknown inspiration game",
	"game_materials_material_id_fkey":       "unknown material",
	"game_materials_game_fkey":              "this game is marked as needing no materials; unset no_materials before adding any",
	"invitations_invited_by_fkey":           "unknown inviting user",
	"invitations_accepted_by_fkey":          "unknown invite accepting user",
	"invitations_revoked_by_fkey":           "unknown invite revoking user",
	"join_requests_requester_fkey":          "unknown requesting user",
}

var inUseMessages = map[string]string{
	"categories_family_id_fkey":        "that family still has categories",
	"game_authors_user_id_fkey":        "that user still has games",
	"games_has_variations":             "this game has variations",
	"games_original_not_variant_fkey":  "this game has variants; a variant's original must stay published",
	"game_categories_category_id_fkey": "that category is still used by a game",
	"game_locations_location_id_fkey":  "that location is still used by a game",
	"game_materials_material_id_fkey":  "that material is still used by a game",
	"game_materials_game_fkey":         "this game still lists materials; remove them before marking it as needing no materials",
}

func (s *Server) writeStoreError(w http.ResponseWriter, r *http.Request, err error) {
	status, msg := storeErrorResponse(err)
	logger := loggerFrom(r.Context())

	if status == http.StatusInternalServerError {
		logger.Error("Unhandled store error", "error", err)
	}

	if writeErr := writeErrorJSON(w, status, msg); writeErr != nil {
		logger.Error("Failed to write error response", "error", writeErr)
	}
}

func storeErrorResponse(err error) (int, string) {
	var unknownFilter *store.UnknownFilterError
	var unknownBlock *store.UnknownBlockError
	var unknownAssociation *store.UnknownAssociationError

	switch {
	case errors.Is(err, store.ErrNotFound):
		return http.StatusNotFound, "not found"

	case errors.As(err, &unknownFilter):
		return http.StatusBadRequest, unknownFilter.Error()

	case errors.As(err, &unknownBlock):
		return http.StatusUnprocessableEntity, unknownBlock.Error()

	case errors.As(err, &unknownAssociation):
		return http.StatusUnprocessableEntity, unknownAssociation.Error()

	case errors.Is(err, store.ErrInUse):
		return http.StatusConflict, message(err, inUseMessages, "still referenced by other records")

	case errors.Is(err, store.ErrConflict):
		return http.StatusConflict, message(err, conflictMessages, "already exists")

	case errors.Is(err, store.ErrForbidden):
		return http.StatusForbidden, msgForbidden

	case errors.Is(err, store.ErrInvalid):
		return http.StatusUnprocessableEntity, message(err, invalidMessages, "invalid request")

	default:
		return http.StatusInternalServerError, msgInternalError
	}
}

func message(err error, messages map[string]string, fallback string) string {
	var ce *store.ConstraintError
	if !errors.As(err, &ce) {
		return fallback
	}
	if msg, ok := messages[ce.Constraint]; ok {
		return msg
	}
	return fallback
}

func (s *Server) writeBadRequest(w http.ResponseWriter, msg string) {
	if err := writeErrorJSON(w, http.StatusBadRequest, msg); err != nil {
		slog.Error("Failed to write bad request response", "error", err)
	}
}

func (s *Server) writeUnprocessable(w http.ResponseWriter, msg string) {
	if err := writeErrorJSON(w, http.StatusUnprocessableEntity, msg); err != nil {
		slog.Error("Failed to write unprocessable entity response", "error", err)
	}
}

func (s *Server) writeIncomplete(w http.ResponseWriter, failures []string) {
	body := struct {
		Error   string   `json:"error"`
		Details []string `json:"details"`
	}{msgIncompleteDraft, failures}

	if err := writeJSON(w, http.StatusUnprocessableEntity, body); err != nil {
		slog.Error("Failed to write incomplete draft response", "error", err)
	}
}

func (s *Server) writeUnauthorized(w http.ResponseWriter, msg string) {
	if err := writeErrorJSON(w, http.StatusUnauthorized, msg); err != nil {
		slog.Error("Failed to write unauthorized request response", "error", err)
	}
}

func (s *Server) writeInternalError(w http.ResponseWriter, r *http.Request, msg string, args ...any) {
	logger := loggerFrom(r.Context())
	logger.Error(msg, args...)

	if err := writeErrorJSON(w, http.StatusInternalServerError, msgInternalError); err != nil {
		logger.Error("Failed to write internal error response", "error", err)
	}
}

func (s *Server) writeForbidden(w http.ResponseWriter, msg string) {
	if err := writeErrorJSON(w, http.StatusForbidden, msg); err != nil {
		slog.Error("Failed to write forbidden request response", "error", err)
	}
}

func retryAfterSeconds(d time.Duration) string {
	secs := int(math.Ceil(d.Seconds()))
	if secs < 1 {
		secs = 1
	}

	return strconv.Itoa(secs)
}

func (s *Server) writeRateLimited(w http.ResponseWriter, r *http.Request, wait time.Duration, logArgs ...any) {
	logger := loggerFrom(r.Context())
	logger.Warn("Rate limited", logArgs...)

	w.Header().Set("Retry-After", retryAfterSeconds(wait))
	if err := writeErrorJSON(w, http.StatusTooManyRequests, msgTooManyRequests); err != nil {
		logger.Error("Failed to write rate limited response", "error", err)
	}
}

func maskEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at < 1 {
		return "***"
	}

	return email[:1] + "***" + email[at:]
}
