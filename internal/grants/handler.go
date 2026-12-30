package grants

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/stepup"
)

// Handler exposes the access-key delivery and the initiative grants. Routes
// require a session and the principal role; the revocation also requires a
// recent authentication. app mounts them behind the initiatives' expiry check.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the routes under /api/v1.
func (h *Handler) Routes(r chi.Router) {
	principal := identity.RequireRole(identity.RolePrincipal)
	recent := stepup.Require(h.svc.d.Clock)
	r.With(principal).Put("/users/{user_id}/keys", h.keys)
	r.With(principal).Get("/users/{user_id}/grants", h.listForUser)
	r.With(principal).Get("/initiatives/{initiative_id}/grants", h.list)
	r.With(principal).Post("/initiatives/{initiative_id}/grants/review", h.review)
	r.With(principal).Put("/initiatives/{initiative_id}/grants/{user_id}", h.put)
	r.With(principal, recent).Post("/initiatives/{initiative_id}/grants/{user_id}/revoke", h.revoke)
}

func actor(r *http.Request) identity.Actor {
	a, _ := identity.From(r.Context())
	return a
}

func (h *Handler) keys(w http.ResponseWriter, r *http.Request) {
	var in KeysInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if err := h.svc.DeliverKeys(r.Context(), actor(r), chi.URLParam(r, "user_id"), in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.List(r.Context(), actor(r), chi.URLParam(r, "initiative_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string][]Grant{"items": items})
}

func (h *Handler) listForUser(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListForUser(r.Context(), actor(r), chi.URLParam(r, "user_id"), r.URL.Query().Get("school_year_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string][]UserGrant{"items": items})
}

func (h *Handler) put(w http.ResponseWriter, r *http.Request) {
	var in PutInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	g, err := h.svc.Put(r.Context(), actor(r), chi.URLParam(r, "initiative_id"), chi.URLParam(r, "user_id"), in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, g)
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	var in RevokeInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if err := h.svc.Revoke(r.Context(), actor(r), chi.URLParam(r, "initiative_id"), chi.URLParam(r, "user_id"), in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) review(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Review(r.Context(), actor(r), chi.URLParam(r, "initiative_id")); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
