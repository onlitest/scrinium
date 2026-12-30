package compliance

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
)

// Handler exposes the documents.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the routes under /api/v1; they require a session.
func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(identity.RequireRole(identity.RolePrincipal))
		r.Post("/initiatives/{initiative_id}/dossier", h.dossier)
		r.Post("/technical-sheet", h.technicalSheet)
	})
}

func (h *Handler) dossier(w http.ResponseWriter, r *http.Request) {
	by, _ := identity.From(r.Context())
	name, pdf, err := h.svc.Dossier(r.Context(), by, chi.URLParam(r, "initiative_id"))
	write(w, r, name, pdf, err)
}

func (h *Handler) technicalSheet(w http.ResponseWriter, r *http.Request) {
	by, _ := identity.From(r.Context())
	name, pdf, err := h.svc.TechnicalSheet(r.Context(), by)
	write(w, r, name, pdf, err)
}

func write(w http.ResponseWriter, r *http.Request, name string, pdf []byte, err error) {
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WritePDF(w, name, pdf)
}
