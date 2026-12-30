package integrity

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
)

// Handler exposes the verification and its reports.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the routes under /api/v1; they require a session.
func (h *Handler) Routes(r chi.Router) {
	r = r.With(identity.RequireRole(identity.RolePrincipal))
	r.Post("/audit/verify", h.verify)
	r.Get("/audit/integrity-reports", h.reports)
	r.Post("/audit/integrity-reports", h.create)
	r.Get("/audit/integrity-reports/{report_id}/pdf", h.pdf)
}

func actor(r *http.Request) identity.Actor {
	a, _ := identity.From(r.Context())
	return a
}

func respond[T any](w http.ResponseWriter, r *http.Request, status int, v T, err error) {
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, status, v)
}

func (h *Handler) verify(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Verify(r.Context(), actor(r))
	respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.CreateReport(r.Context(), actor(r))
	respond(w, r, http.StatusCreated, out, err)
}

func (h *Handler) reports(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.Reports(r.Context(), actor(r))
	respond(w, r, http.StatusOK, map[string][]Report{"items": items}, err)
}

func (h *Handler) pdf(w http.ResponseWriter, r *http.Request) {
	name, pdf, err := h.svc.ReportPDF(r.Context(), actor(r), chi.URLParam(r, "report_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WritePDF(w, name, pdf)
}
