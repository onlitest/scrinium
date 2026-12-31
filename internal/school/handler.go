package school

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
)

// Handler exposes the first-run endpoints and /school.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the first-run routes under /api/v1; they need no session.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/setup/status", h.status)
	r.Post("/setup", h.setup)
}

// ProfileRoutes mounts /school; it requires a session.
func (h *Handler) ProfileRoutes(r chi.Router) {
	r = r.With(identity.RequireRole(identity.RolePrincipal))
	r.Get("/school", h.profile)
	r.Put("/school", h.updateProfile)
	r.Get("/school/management", h.management)
	r.Put("/school/management", h.updateManagement)
}

func (h *Handler) management(w http.ResponseWriter, r *http.Request) {
	a, _ := identity.From(r.Context())
	m, err := h.svc.Management(r.Context(), a)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, m)
}

func (h *Handler) updateManagement(w http.ResponseWriter, r *http.Request) {
	var in ManagementInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	a, _ := identity.From(r.Context())
	m, err := h.svc.UpdateManagement(r.Context(), a, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, m)
}

func (h *Handler) profile(w http.ResponseWriter, r *http.Request) {
	a, _ := identity.From(r.Context())
	p, err := h.svc.Profile(r.Context(), a)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, p)
}

func (h *Handler) updateProfile(w http.ResponseWriter, r *http.Request) {
	var in ProfileInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	a, _ := identity.From(r.Context())
	p, err := h.svc.UpdateProfile(r.Context(), a, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, p)
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Status(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) setup(w http.ResponseWriter, r *http.Request) {
	var in SetupInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	code, err := h.svc.Setup(r.Context(), in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, map[string]string{"activation_code": code})
}
