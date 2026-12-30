package users

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/stepup"
)

// AdminRoutes mounts the account management routes under /api/v1. They
// require a session and the principal role; the revocation also requires a
// recent authentication.
func (h *Handler) AdminRoutes(r chi.Router) {
	principal := identity.RequireRole(identity.RolePrincipal)
	recent := stepup.Require(h.svc.d.Clock)
	r.With(principal).Get("/users", h.list)
	r.With(principal).Post("/users", h.invite)
	r.With(principal).Get("/users/lock-notices", h.lockNotices)
	r.With(principal).Post("/users/lock-notices/ack", h.ackLocks)
	r.With(principal).Post("/users/{user_id}/invitation", h.renew)
	r.With(principal, recent).Post("/users/{user_id}/reactivation", h.reactivate)
	r.With(principal, recent).Post("/users/{user_id}/revoke", h.revoke)
}

func actor(r *http.Request) identity.Actor {
	a, _ := identity.From(r.Context())
	return a
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.List(r.Context(), actor(r).SchoolID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string][]Account{"items": items})
}

func (h *Handler) invite(w http.ResponseWriter, r *http.Request) {
	var in InviteInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	inv, err := h.svc.InviteUser(r.Context(), actor(r), in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, inv)
}

func (h *Handler) renew(w http.ResponseWriter, r *http.Request) {
	inv, err := h.svc.RenewInvitation(r.Context(), actor(r), chi.URLParam(r, "user_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, inv)
}

func (h *Handler) reactivate(w http.ResponseWriter, r *http.Request) {
	inv, err := h.svc.Reactivate(r.Context(), actor(r), chi.URLParam(r, "user_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, inv)
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	var in RevokeInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if err := h.svc.Revoke(r.Context(), actor(r), chi.URLParam(r, "user_id"), in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) lockNotices(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.LockNotices(r.Context(), actor(r).SchoolID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string][]LockNotice{"items": items})
}

func (h *Handler) ackLocks(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.AcknowledgeLocks(r.Context(), actor(r).SchoolID); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
