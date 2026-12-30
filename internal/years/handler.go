package years

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/users"
)

// Handler exposes /me/keys and /school-years. Routes require a session.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the routes under /api/v1.
func (h *Handler) Routes(r chi.Router) {
	principal := identity.RequireRole(identity.RolePrincipal)
	r.Get("/me/keys", h.keys)
	r.Get("/school-years", h.list)
	r.With(principal).Post("/school-years", h.open)
	r.With(principal).Post("/school-years/{school_year_id}/recovery/verify", h.verify)
}

func actor(r *http.Request) identity.Actor {
	a, _ := identity.From(r.Context())
	return a
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	ys, err := h.svc.List(r.Context(), actor(r).SchoolID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string][]Year{"items": ys})
}

func (h *Handler) open(w http.ResponseWriter, r *http.Request) {
	var in OpenInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	y, err := h.svc.Open(r.Context(), actor(r), in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, y)
}

func (h *Handler) verify(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CheckCode *string `json:"check_code"`
	}
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	code := ""
	if in.CheckCode != nil {
		code = *in.CheckCode
	}
	if err := h.svc.VerifyRecovery(r.Context(), actor(r), chi.URLParam(r, "school_year_id"), code); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) keys(w http.ResponseWriter, r *http.Request) {
	k, err := h.svc.Keys(r.Context(), actor(r))
	if err != nil {
		if err == users.ErrNoUser {
			err = httpapi.ErrUnauthenticated
		}
		httpapi.WriteError(w, r, err)
		return
	}
	type yearJSON struct {
		SchoolYearID   string `json:"school_year_id"`
		WrappedYearKey string `json:"wrapped_year_key"`
	}
	years := make([]yearJSON, 0, len(k.Years))
	for _, y := range k.Years {
		years = append(years, yearJSON{SchoolYearID: y.SchoolYearID, WrappedYearKey: httpapi.B64(y.Wrapped)})
	}
	type initiativeJSON struct {
		InitiativeID string `json:"initiative_id"`
		WrappedKey   string `json:"wrapped_key"`
	}
	inits := make([]initiativeJSON, 0, len(k.Initiatives))
	for _, i := range k.Initiatives {
		inits = append(inits, initiativeJSON{InitiativeID: i.InitiativeID, WrappedKey: httpapi.B64(i.Wrapped)})
	}
	var reg *string
	if k.RegistryKey != nil {
		v := httpapi.B64(k.RegistryKey)
		reg = &v
	}
	httpapi.WriteJSON(w, http.StatusOK, struct {
		PublicKey           string           `json:"public_key"`
		EncryptedPrivateKey string           `json:"encrypted_private_key"`
		Argon2              users.Argon2JSON `json:"argon2"`
		RegistryKey         *string          `json:"registry_key"`
		SchoolYears         []yearJSON       `json:"school_years"`
		Initiatives         []initiativeJSON `json:"initiatives"`
	}{
		PublicKey: httpapi.B64(k.User.PublicKey), EncryptedPrivateKey: httpapi.B64(k.User.EncryptedPrivateKey),
		Argon2: k.User.Argon2.JSON(), RegistryKey: reg, SchoolYears: years,
		Initiatives: inits,
	})
}
