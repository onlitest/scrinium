package consultations

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/students"
)

// Handler exposes POST /consultations. It requires a session. The step-up
// check is made by the service and not by the middleware, because here an
// expired one is recorded as a denied attempt. app mounts it behind the
// initiatives' expiry check.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the routes under /api/v1.
func (h *Handler) Routes(r chi.Router) {
	staff := identity.RequireRole(identity.RolePrincipal, identity.RoleTeacher)
	r.With(staff).Post("/consultations", h.lookup)
}

type credentialJSON struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	AiIDEnc string `json:"ai_id_enc"`
}

type studentJSON struct {
	ID               string           `json:"id"`
	EncryptedProfile string           `json:"encrypted_profile"`
	Classes          []students.Class `json:"classes"`
}

func (h *Handler) lookup(w http.ResponseWriter, r *http.Request) {
	a, _ := identity.From(r.Context())
	var in LookupInput
	bodyErr := httpapi.DecodeJSON(w, r, &in, 0)
	out, err := h.svc.Lookup(r.Context(), a, in, bodyErr)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	// Never the initial password.
	httpapi.WriteJSON(w, http.StatusOK, struct {
		ConsultationID string         `json:"consultation_id"`
		InitiativeID   string         `json:"initiative_id"`
		Credential     credentialJSON `json:"credential"`
		Student        studentJSON    `json:"student"`
	}{
		ConsultationID: out.ConsultationID, InitiativeID: out.InitiativeID,
		Credential: credentialJSON{ID: out.Credential.ID, Status: out.Credential.Status,
			AiIDEnc: httpapi.B64(out.Credential.AiIDEnc)},
		Student: studentJSON{ID: out.Student.ID, EncryptedProfile: httpapi.B64(out.Student.EncryptedProfile),
			Classes: out.Student.Classes},
	})
}
