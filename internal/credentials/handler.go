package credentials

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/stepup"
)

// maxGenerateBody bounds the generation request (up to 2000 credentials).
const maxGenerateBody = 16 << 20

// Handler exposes the credential routes. They require a session: principals
// may use every initiative, teachers those with an active grant. Export,
// print, password, revoke and replace also require a recent authentication
// (step-up). app mounts them behind the initiatives' expiry check.
//
// An error decoding the body goes to the service, which reports it only
// after the grant check (spec fetta-3 §4.5).
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the routes under /api/v1.
func (h *Handler) Routes(r chi.Router) {
	staff := identity.RequireRole(identity.RolePrincipal, identity.RoleTeacher)
	recent := stepup.Require(h.svc.d.Clock)
	r.With(staff).Get("/students/{student_id}/initiatives", h.studentInitiatives)
	r.With(staff).Get("/initiatives/{initiative_id}/credentials", h.list)
	r.With(staff).Post("/initiatives/{initiative_id}/credentials", h.generate)
	r.With(staff, recent).Post("/initiatives/{initiative_id}/export", h.export)
	r.With(staff, recent).Post("/initiatives/{initiative_id}/print", h.print)
	r.With(staff, recent).Post("/credentials/{credential_id}/password", h.password)
	r.With(staff, recent).Post("/credentials/{credential_id}/revoke", h.revoke)
	r.With(staff, recent).Post("/credentials/{credential_id}/replace", h.replace)
}

func actor(r *http.Request) identity.Actor {
	a, _ := identity.From(r.Context())
	return a
}

func (h *Handler) studentInitiatives(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.StudentInitiatives(r.Context(), actor(r), chi.URLParam(r, "student_id"), r.URL.Query().Get("school_year_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string][]StudentInitiative{"items": items})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.List(r.Context(), actor(r), chi.URLParam(r, "initiative_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string][]Item{"items": items})
}

func (h *Handler) generate(w http.ResponseWriter, r *http.Request) {
	var in GenerateInput
	bodyErr := httpapi.DecodeJSON(w, r, &in, maxGenerateBody)
	n, err := h.svc.Generate(r.Context(), actor(r), chi.URLParam(r, "initiative_id"), in, bodyErr)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, map[string]int{"created": n})
}

func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	var in ExportInput
	bodyErr := httpapi.DecodeJSON(w, r, &in, 0)
	out, err := h.svc.Export(r.Context(), actor(r), chi.URLParam(r, "initiative_id"), in, bodyErr)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) print(w http.ResponseWriter, r *http.Request) {
	var in PrintInput
	bodyErr := httpapi.DecodeJSON(w, r, &in, 0)
	out, err := h.svc.Print(r.Context(), actor(r), chi.URLParam(r, "initiative_id"), in, bodyErr)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) password(w http.ResponseWriter, r *http.Request) {
	var in PasswordInput
	bodyErr := httpapi.DecodeJSON(w, r, &in, 0)
	if err := h.svc.ResetPassword(r.Context(), actor(r), chi.URLParam(r, "credential_id"), in, bodyErr); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	var in RevokeInput
	bodyErr := httpapi.DecodeJSON(w, r, &in, 0)
	if err := h.svc.Revoke(r.Context(), actor(r), chi.URLParam(r, "credential_id"), in, bodyErr); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) replace(w http.ResponseWriter, r *http.Request) {
	var in SecretInput
	bodyErr := httpapi.DecodeJSON(w, r, &in, 0)
	id, err := h.svc.Replace(r.Context(), actor(r), chi.URLParam(r, "credential_id"), in, bodyErr)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, map[string]string{"id": id})
}
