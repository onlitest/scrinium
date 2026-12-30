package anchoring

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/ots"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// Handler exposes /audit/anchoring and /audit/anchors.
type Handler struct{ svc *Service }

// NewHandler returns the HTTP handler of the module.
func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

// Routes mounts the routes under /api/v1; they require a session.
func (h *Handler) Routes(r chi.Router) {
	r = r.With(identity.RequireRole(identity.RolePrincipal))
	r.Get("/audit/anchoring", h.state)
	r.Put("/audit/anchoring", h.set)
	r.Get("/audit/anchors", h.list)
	r.Get("/audit/anchors/{anchor_id}/proof", h.proof)
}

func respond[T any](w http.ResponseWriter, r *http.Request, v T, err error) {
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, v)
}

func (h *Handler) state(w http.ResponseWriter, r *http.Request) {
	a, _ := identity.From(r.Context())
	st, err := h.svc.State(r.Context(), a)
	respond(w, r, st, err)
}

func (h *Handler) set(w http.ResponseWriter, r *http.Request) {
	a, _ := identity.From(r.Context())
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if in.Enabled == nil {
		httpapi.WriteError(w, r, httpapi.InvalidField("enabled", "Required."))
		return
	}
	st, err := h.svc.SetEnabled(r.Context(), a, *in.Enabled)
	respond(w, r, st, err)
}

type anchorView struct {
	ID          string  `json:"id"`
	Day         string  `json:"day"`
	Seq         int64   `json:"seq"`
	Hash        string  `json:"hash"`
	Status      string  `json:"status"`
	SubmittedAt *string `json:"submitted_at"`
	BlockHeight *int64  `json:"block_height"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	a, _ := identity.From(r.Context())
	fields := httpapi.Fields{}
	page := httpapi.ReadPage(fields, r.URL.Query())
	if err := fields.Err(); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.svc.anchors(r.Context(), a, page)
	respond(w, r, out, err)
}

func (s *Service) anchors(ctx context.Context, by identity.Actor, page httpapi.Page) (httpapi.List[anchorView], error) {
	out := httpapi.List[anchorView]{Items: []anchorView{}}
	q := s.d.Store.Queries
	var err error
	if out.Total, err = q.CountAnchors(ctx, by.SchoolID); err != nil {
		return out, fmt.Errorf("anchoring: count: %w", err)
	}
	rows, err := q.ListAnchors(ctx, sqlcdb.ListAnchorsParams{SchoolID: by.SchoolID, Limit: page.Limit(), Offset: page.Offset()})
	if err != nil {
		return out, fmt.Errorf("anchoring: list: %w", err)
	}
	for _, a := range rows {
		v := anchorView{ID: a.ID, Day: a.Day, Seq: a.Seq, Hash: hex.EncodeToString(a.RowHash), Status: a.Status, SubmittedAt: httpapi.OptTime(a.SubmittedAt)}
		if a.BlockHeight.Valid {
			v.BlockHeight = &a.BlockHeight.Int64
		}
		out.Items = append(out.Items, v)
	}
	return out, nil
}

func (h *Handler) proof(w http.ResponseWriter, r *http.Request) {
	a, _ := identity.From(r.Context())
	name, archive, err := h.svc.archive(r.Context(), a, chi.URLParam(r, "anchor_id"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteFile(w, "application/zip", name, archive)
}

// archive packs the anchored text with its proof: with the two files any
// OpenTimestamps client can check it.
func (s *Service) archive(ctx context.Context, by identity.Actor, id string) (name string, archive []byte, err error) {
	a, err := s.d.Store.Queries.GetAnchor(ctx, sqlcdb.GetAnchorParams{ID: id, SchoolID: by.SchoolID})
	if store.IsNotFound(err) {
		return "", nil, httpapi.ErrNotFound
	}
	if err != nil {
		return "", nil, fmt.Errorf("anchoring: anchor: %w", err)
	}
	if a.Status == StatusQueued || len(a.Proof) == 0 {
		return "", nil, errNotSubmitted
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	statement := fmt.Sprintf("registro-%d.txt", a.Seq)
	for _, f := range []struct {
		name string
		data []byte
	}{{statement, ots.Statement(a.Seq, a.RowHash)}, {statement + ".ots", a.Proof}} {
		w, err := z.Create(f.name)
		if err == nil {
			_, err = w.Write(f.data)
		}
		if err != nil {
			return "", nil, fmt.Errorf("anchoring: archive: %w", err)
		}
	}
	if err := z.Close(); err != nil {
		return "", nil, fmt.Errorf("anchoring: archive: %w", err)
	}
	return fmt.Sprintf("ancora-registro-%d.zip", a.Seq), buf.Bytes(), nil
}
