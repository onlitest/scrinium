package users

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
)

// PasswordRoutes mounts the change of the user's own password (US-37)
// under /api/v1. They require a session of any role; the request itself
// carries both factors, so there is no step-up.
func (h *Handler) PasswordRoutes(r chi.Router) {
	r.Post("/me/password/start", h.startPasswordChange)
	r.Post("/me/password", h.changePassword)
}

func (h *Handler) startPasswordChange(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.StartPasswordChange(actor(r))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]Argon2JSON{"argon2": p.JSON()})
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var in PasswordInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if err := h.svc.ChangePassword(r.Context(), actor(r), in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
