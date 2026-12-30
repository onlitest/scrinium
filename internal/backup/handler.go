package backup

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/stepup"
)

// Handler exposes /backups. Files never travel over the API.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the routes under /api/v1; they require a session.
func (h *Handler) Routes(r chi.Router) {
	principal := identity.RequireRole(identity.RolePrincipal)
	r.With(principal).Get("/backups", h.status)
	r.With(principal).Post("/backups", h.create)
	r.With(principal).Put("/backups/folder", h.setFolder)
	r.With(principal, stepup.Require(h.svc.d.Clock)).Post("/backups/cleanup", h.cleanUp)
}

func actor(r *http.Request) identity.Actor {
	a, _ := identity.From(r.Context())
	return a
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Status(r.Context(), actor(r).SchoolID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Create(r.Context(), actor(r))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) setFolder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Folder *string `json:"folder"`
	}
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	st, err := h.svc.SetFolder(r.Context(), actor(r), in.Folder)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) cleanUp(w http.ResponseWriter, r *http.Request) {
	n, err := h.svc.CleanUp(r.Context(), actor(r))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]int{"deleted": n})
}
