package recovery

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/stepup"
	"github.com/onlitest/scrinium/internal/users"
)

// Handler exposes the recovery and the replacement of the sheet.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the recovery routes under /api/v1. They need no session: the
// proof of the recovery key takes its place.
func (h *Handler) Routes(r chi.Router) {
	r.Post("/recovery", h.start)
	r.Post("/recovery/{recovery_id}/prove", h.prove)
	r.Post("/recovery/{recovery_id}/totp", h.totp)
	r.Post("/recovery/{recovery_id}/complete", h.complete)
}

// SheetRoutes mounts the routes of the new sheet; they require a session.
func (h *Handler) SheetRoutes(r chi.Router) {
	r = r.With(identity.RequireRole(identity.RolePrincipal), stepup.Require(h.svc.d.Clock))
	r.Post("/school-years/{school_year_id}/recovery/prepare", h.prepareSheet)
	r.Put("/school-years/{school_year_id}/recovery", h.replaceSheet)
}

func actor(r *http.Request) identity.Actor {
	a, _ := identity.From(r.Context())
	return a
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request) {
	var in StartInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.svc.Start(r.Context(), in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) prove(w http.ResponseWriter, r *http.Request) {
	var in ProveInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.svc.Prove(r.Context(), chi.URLParam(r, "recovery_id"), in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) totp(w http.ResponseWriter, r *http.Request) {
	var in users.TOTPInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	secret, uri, err := h.svc.TOTP(chi.URLParam(r, "recovery_id"), in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"secret": secret, "otpauth_uri": uri})
}

func (h *Handler) complete(w http.ResponseWriter, r *http.Request) {
	var in CompleteInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if err := h.svc.Complete(r.Context(), chi.URLParam(r, "recovery_id"), in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) prepareSheet(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.PrepareSheet(r.Context(), actor(r), chi.URLParam(r, "school_year_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) replaceSheet(w http.ResponseWriter, r *http.Request) {
	var in SheetInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if err := h.svc.ReplaceSheet(r.Context(), actor(r), chi.URLParam(r, "school_year_id"), in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
