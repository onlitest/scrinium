package lifecycle

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/snapshot"
	"github.com/onlitest/scrinium/internal/stepup"
)

// Handler exposes the closing of the years and /deletion-reports. app mounts
// it behind the expiry check of the initiatives.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the routes under /api/v1; they require a session.
func (h *Handler) Routes(r chi.Router) {
	r = r.With(identity.RequireRole(identity.RolePrincipal))
	r.Get("/school-years/{school_year_id}/closing", h.closing)
	r.Post("/school-years/{school_year_id}/sheet-destroyed", h.sheetDestroyed)
	r.Get("/deletion-reports", h.reports)
	r.Get("/deletion-reports/{report_id}/pdf", h.reportPDF)
	r = r.With(stepup.Require(h.svc.d.Clock))
	r.Post("/school-years/{school_year_id}/closing/snapshot", h.snapshot)
	r.Post("/school-years/{school_year_id}/close", h.close)
}

func actor(r *http.Request) identity.Actor {
	a, _ := identity.From(r.Context())
	return a
}

func yearID(r *http.Request) string { return chi.URLParam(r, "school_year_id") }

func respond[T any](w http.ResponseWriter, r *http.Request, v T, err error) {
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, v)
}

func (h *Handler) closing(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Closing(r.Context(), actor(r), yearID(r))
	respond(w, r, out, err)
}

func (h *Handler) snapshot(w http.ResponseWriter, r *http.Request) {
	var in SnapshotInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.svc.Snapshot(r.Context(), actor(r), yearID(r), in)
	respond(w, r, out, err)
}

func (h *Handler) close(w http.ResponseWriter, r *http.Request) {
	var in CloseInput
	if err := httpapi.DecodeJSON(w, r, &in, snapshot.MaxBody); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.svc.Close(r.Context(), actor(r), yearID(r), in)
	respond(w, r, out, err)
}

func (h *Handler) sheetDestroyed(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ConfirmSheetDestroyed(r.Context(), actor(r), yearID(r))
	respond(w, r, out, err)
}

func (h *Handler) reports(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.Reports(r.Context(), actor(r))
	respond(w, r, map[string][]Report{"items": items}, err)
}

func (h *Handler) reportPDF(w http.ResponseWriter, r *http.Request) {
	name, pdf, err := h.svc.ReportPDF(r.Context(), actor(r), chi.URLParam(r, "report_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WritePDF(w, name, pdf)
}
