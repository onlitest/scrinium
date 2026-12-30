package students

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
)

// maxImportBody bounds the import request body.
const maxImportBody = 64 << 20

// Handler exposes classes and students. Routes require a session; principals
// and teachers may use them.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the routes under /api/v1.
func (h *Handler) Routes(r chi.Router) {
	staff := identity.RequireRole(identity.RolePrincipal, identity.RoleTeacher)
	r.With(staff).Get("/school-years/{school_year_id}/classes", h.listClasses)
	r.With(staff).Post("/school-years/{school_year_id}/classes", h.createClass)
	r.With(staff).Get("/students", h.list)
	r.With(staff).Post("/students", h.create)
	r.With(staff).Post("/students/import", h.importRows)
	r.With(staff).Put("/students/{student_id}", h.update)
}

func actor(r *http.Request) identity.Actor {
	a, _ := identity.From(r.Context())
	return a
}

func (h *Handler) listClasses(w http.ResponseWriter, r *http.Request) {
	cls, err := h.svc.ListClasses(r.Context(), actor(r), chi.URLParam(r, "school_year_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string][]Class{"items": cls})
}

func (h *Handler) createClass(w http.ResponseWriter, r *http.Request) {
	var in ClassInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	c, err := h.svc.CreateClass(r.Context(), actor(r), chi.URLParam(r, "school_year_id"), in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, c)
}

// studentJSON is the Student schema.
type studentJSON struct {
	ID               string  `json:"id"`
	EncryptedProfile string  `json:"encrypted_profile"`
	LookupHMAC       *string `json:"lookup_hmac"`
	Status           string  `json:"status"`
	Classes          []Class `json:"classes"`
}

func toJSON(s Student) studentJSON {
	out := studentJSON{ID: s.ID, EncryptedProfile: httpapi.B64(s.EncryptedProfile), Status: s.Status, Classes: s.Classes}
	if s.LookupHMAC != nil {
		v := httpapi.B64(s.LookupHMAC)
		out.LookupHMAC = &v
	}
	if out.Classes == nil {
		out.Classes = []Class{}
	}
	return out
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	fl := httpapi.Fields{}
	f := Filter{SchoolYearID: strings.ToLower(q.Get("school_year_id"))}
	if !validUUID(f.SchoolYearID) {
		fl.Add("school_year_id", "Required UUID.")
	}
	if v := q.Get("grade"); v != "" {
		g, err := strconv.Atoi(v)
		if err != nil || g < MinGrade || g > MaxGrade {
			fl.Add("grade", "Must be between 1 and 5.")
		}
		f.Grade = g
	}
	if v := q.Get("section"); v != "" {
		f.Section = strings.ToUpper(strings.TrimSpace(v))
	}
	if q.Has("track") {
		t := strings.TrimSpace(q.Get("track"))
		f.Track = &t
	}
	if v := q.Get("class_id"); v != "" {
		if f.ClassID = strings.ToLower(v); !validUUID(f.ClassID) {
			fl.Add("class_id", "Must be a UUID.")
		}
	}
	if v := q.Get("include_unassigned"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			fl.Add("include_unassigned", "Must be true or false.")
		}
		f.IncludeUnassigned = b
	}
	if err := fl.Err(); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	list, err := h.svc.List(r.Context(), actor(r), f)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	items := make([]studentJSON, 0, len(list))
	for _, s := range list {
		items = append(items, toJSON(s))
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string][]studentJSON{"items": items})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in StudentInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	s, err := h.svc.Create(r.Context(), actor(r), in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, toJSON(s))
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	var in StudentInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	s, err := h.svc.Update(r.Context(), actor(r), chi.URLParam(r, "student_id"), in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, toJSON(s))
}

func (h *Handler) importRows(w http.ResponseWriter, r *http.Request) {
	var in ImportInput
	if err := httpapi.DecodeJSON(w, r, &in, maxImportBody); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	res, err := h.svc.Import(r.Context(), actor(r), in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, res)
}
