package initiatives

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
)

// Handler exposes /initiatives. Routes require a session; teachers may only
// read the initiatives they have an active grant for. app mounts them behind
// CheckExpiry.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the routes under /api/v1.
func (h *Handler) Routes(r chi.Router) {
	principal := identity.RequireRole(identity.RolePrincipal)
	staff := identity.RequireRole(identity.RolePrincipal, identity.RoleTeacher)
	r.With(staff).Get("/initiatives", h.list)
	r.With(principal).Post("/initiatives", h.create)
	r.With(principal).Get("/initiatives/notices", h.notices)
	r.With(principal).Post("/initiatives/notices/ack", h.ack)
	r.With(staff).Get("/initiatives/{initiative_id}", h.get)
	r.With(principal).Put("/initiatives/{initiative_id}", h.update)
	r.With(principal).Post("/initiatives/{initiative_id}/suspend", h.suspend)
	r.With(principal).Post("/initiatives/{initiative_id}/resume", h.resume)
	r.With(principal).Get("/initiatives/{initiative_id}/authorization", h.authorization)
	r.With(principal).Put("/initiatives/{initiative_id}/authorization", h.updateAuthorization)
	r.With(principal).Get("/initiatives/{initiative_id}/authorization-report", h.authorizationReport)
}

func actor(r *http.Request) identity.Actor {
	a, _ := identity.From(r.Context())
	return a
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.List(r.Context(), actor(r), r.URL.Query().Get("school_year_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string][]Initiative{"items": items})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	ini, err := h.svc.Create(r.Context(), actor(r), in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, ini)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	ini, err := h.svc.Get(r.Context(), actor(r), chi.URLParam(r, "initiative_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, ini)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	var in UpdateInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	ini, err := h.svc.Update(r.Context(), actor(r), chi.URLParam(r, "initiative_id"), in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, ini)
}

func (h *Handler) suspend(w http.ResponseWriter, r *http.Request) {
	ini, err := h.svc.Suspend(r.Context(), actor(r), chi.URLParam(r, "initiative_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, ini)
}

func (h *Handler) resume(w http.ResponseWriter, r *http.Request) {
	ini, err := h.svc.Resume(r.Context(), actor(r), chi.URLParam(r, "initiative_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, ini)
}

func (h *Handler) notices(w http.ResponseWriter, r *http.Request) {
	n, err := h.svc.Notices(r.Context(), actor(r))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, n)
}

func (h *Handler) ack(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.AcknowledgeExpired(r.Context(), actor(r)); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) authorization(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Authorization(r.Context(), actor(r), chi.URLParam(r, "initiative_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) updateAuthorization(w http.ResponseWriter, r *http.Request) {
	var in Authorization
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.svc.UpdateAuthorization(r.Context(), actor(r), chi.URLParam(r, "initiative_id"), in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) authorizationReport(w http.ResponseWriter, r *http.Request) {
	name, pdf, err := h.svc.AuthorizationReport(r.Context(), actor(r), chi.URLParam(r, "initiative_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WritePDF(w, name, pdf)
}
