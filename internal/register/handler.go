package register

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/stepup"
)

// Handler exposes the registers.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the routes under /api/v1; they require a session.
func (h *Handler) Routes(r chi.Router) {
	r = r.With(identity.RequireRole(identity.RolePrincipal))
	r.Get("/consultations", h.consultations)
	r.Get("/audit", h.audit)
	r = r.With(stepup.Require(h.svc.clock))
	r.Post("/consultations/export", h.export)
	r.Get("/school-years/{school_year_id}/audit-key", h.auditKey)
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

func (h *Handler) consultations(w http.ResponseWriter, r *http.Request) {
	fields := httpapi.Fields{}
	filter := readConsultationFilter(fields, r.URL.Query())
	page := httpapi.ReadPage(fields, r.URL.Query())
	if err := fields.Err(); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.svc.Consultations(r.Context(), actor(r), filter, page)
	respond(w, r, out, err)
}

func (h *Handler) audit(w http.ResponseWriter, r *http.Request) {
	fields := httpapi.Fields{}
	filter := readAuditFilter(fields, r.URL.Query())
	page := httpapi.ReadPage(fields, r.URL.Query())
	if err := fields.Err(); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.svc.Audit(r.Context(), actor(r), filter, page)
	respond(w, r, out, err)
}

func (h *Handler) auditKey(w http.ResponseWriter, r *http.Request) {
	key, err := h.svc.AuditKey(r.Context(), actor(r), chi.URLParam(r, "school_year_id"))
	respond(w, r, map[string]string{"key": httpapi.B64(key)}, err)
}

func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	var in ExportInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	name, pdf, err := h.svc.Export(r.Context(), actor(r), in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WritePDF(w, name, pdf)
}
