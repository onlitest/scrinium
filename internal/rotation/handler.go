package rotation

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/snapshot"
	"github.com/onlitest/scrinium/internal/stepup"
)

// Handler exposes /keys and /students/cleanup.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the routes under /api/v1; they require a session.
func (h *Handler) Routes(r chi.Router) {
	principal := identity.RequireRole(identity.RolePrincipal)
	r.With(principal).Get("/keys", h.list)
	r.With(principal).Get("/students/cleanup", h.cleanup)
	r = r.With(principal, stepup.Require(h.svc.d.Clock))
	r.Post("/keys/registry/snapshot", h.snapshotRegistry)
	r.Post("/keys/registry/rotate", h.rotateRegistry)
	r.Post("/keys/initiatives/{initiative_id}/snapshot", h.snapshotInitiative)
	r.Post("/keys/initiatives/{initiative_id}/rotate", h.rotateInitiative)
	r.Post("/students/cleanup", h.cleanUp)
}

func actor(r *http.Request) identity.Actor {
	a, _ := identity.From(r.Context())
	return a
}

func respond[T any](w http.ResponseWriter, r *http.Request, v T, err error) {
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, v)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.List(r.Context(), actor(r))
	respond(w, r, out, err)
}

func (h *Handler) snapshotRegistry(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.SnapshotRegistry(r.Context(), actor(r))
	respond(w, r, out, err)
}

func (h *Handler) rotateRegistry(w http.ResponseWriter, r *http.Request) {
	var in RegistryInput
	if err := httpapi.DecodeJSON(w, r, &in, snapshot.MaxBody); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.svc.RotateRegistry(r.Context(), actor(r), in)
	respond(w, r, out, err)
}

func (h *Handler) snapshotInitiative(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.SnapshotInitiative(r.Context(), actor(r), chi.URLParam(r, "initiative_id"))
	respond(w, r, out, err)
}

func (h *Handler) rotateInitiative(w http.ResponseWriter, r *http.Request) {
	var in InitiativeInput
	if err := httpapi.DecodeJSON(w, r, &in, snapshot.MaxBody); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.svc.RotateInitiative(r.Context(), actor(r), chi.URLParam(r, "initiative_id"), in)
	respond(w, r, out, err)
}

func (h *Handler) cleanup(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Cleanup(r.Context(), actor(r))
	respond(w, r, out, err)
}

func (h *Handler) cleanUp(w http.ResponseWriter, r *http.Request) {
	var in CleanupInput
	if err := httpapi.DecodeJSON(w, r, &in, snapshot.MaxBody); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.svc.CleanUp(r.Context(), actor(r), in)
	respond(w, r, out, err)
}
