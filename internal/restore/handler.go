package restore

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
)

// Handler exposes /restore. It needs no session: it works only while no
// school exists.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the routes under /api/v1.
func (h *Handler) Routes(r chi.Router) {
	r.Post("/restore", h.upload)
	r.Post("/restore/{restore_id}", h.restore)
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Upload(r.Context(), http.MaxBytesReader(w, r.Body, MaxFile))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) restore(w http.ResponseWriter, r *http.Request) {
	var in Input
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if err := h.svc.Restore(r.Context(), chi.URLParam(r, "restore_id"), in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
