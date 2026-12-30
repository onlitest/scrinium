package users

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
)

// Handler exposes the activation endpoints (US-05). They need no session.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the routes under /api/v1.
func (h *Handler) Routes(r chi.Router) {
	r.Post("/activation/start", h.start)
	r.Post("/activation/{activation_id}/totp", h.totp)
	r.Post("/activation/{activation_id}/complete", h.complete)
}

// Argon2JSON is the Argon2Params schema.
type Argon2JSON struct {
	Salt        string `json:"salt"`
	MemoryKiB   int    `json:"memory_kib"`
	Iterations  int    `json:"iterations"`
	Parallelism int    `json:"parallelism"`
}

// JSON returns the API representation of the parameters.
func (p Argon2Params) JSON() Argon2JSON {
	return Argon2JSON{Salt: httpapi.B64(p.Salt), MemoryKiB: p.MemoryKiB, Iterations: p.Iterations, Parallelism: p.Parallelism}
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ActivationCode *string `json:"activation_code"`
	}
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if in.ActivationCode == nil || *in.ActivationCode == "" {
		httpapi.WriteError(w, r, httpapi.InvalidField("activation_code", "Required."))
		return
	}
	st, err := h.svc.StartActivation(r.Context(), *in.ActivationCode)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	type userJSON struct {
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Role      string `json:"role"`
		// Username is null unless the account is being reactivated.
		Username *string `json:"username"`
	}
	user := userJSON{FirstName: st.User.FirstName, LastName: st.User.LastName, Role: st.User.Role}
	if st.User.Username != "" {
		user.Username = &st.User.Username
	}
	httpapi.WriteJSON(w, http.StatusOK, struct {
		ActivationID string     `json:"activation_id"`
		User         userJSON   `json:"user"`
		Argon2       Argon2JSON `json:"argon2"`
	}{
		ActivationID: st.ActivationID,
		User:         user,
		Argon2:       st.Argon2.JSON(),
	})
}

func (h *Handler) totp(w http.ResponseWriter, r *http.Request) {
	var in TOTPInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	secret, uri, err := h.svc.CreateTOTP(r.Context(), chi.URLParam(r, "activation_id"), in)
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
	if err := h.svc.CompleteActivation(r.Context(), chi.URLParam(r, "activation_id"), in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
