package updates

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
)

// Handler exposes /updates.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the routes under /api/v1; they require a session.
func (h *Handler) Routes(r chi.Router) {
	r = r.With(identity.RequireRole(identity.RolePrincipal))
	r.Get("/updates", h.state)
	r.Put("/updates", h.set)
	r.Post("/updates/check", h.check)
}

func respond(w http.ResponseWriter, r *http.Request, st State, err error) {
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) state(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.State(r.Context())
	respond(w, r, st, err)
}

func (h *Handler) set(w http.ResponseWriter, r *http.Request) {
	a, _ := identity.From(r.Context())
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if in.Enabled == nil {
		httpapi.WriteError(w, r, httpapi.InvalidField("enabled", "Required."))
		return
	}
	st, err := h.svc.SetEnabled(r.Context(), a, *in.Enabled)
	respond(w, r, st, err)
}

func (h *Handler) check(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Check(r.Context())
	respond(w, r, st, err)
}
