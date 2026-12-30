package rotation

import (
	"bytes"
	"context"
	"fmt"

	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/initiatives"
	"github.com/onlitest/scrinium/internal/snapshot"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/years"
)

// SnapshotCredential is a credential with its ciphertexts.
type SnapshotCredential struct {
	ID                 string  `json:"id"`
	AIIDEnc            string  `json:"ai_id_enc"`
	InitialPasswordEnc *string `json:"initial_password_enc"`
}

// InitiativeSnapshot is everything encrypted with, or wrapped from, the key
// of an initiative.
type InitiativeSnapshot struct {
	Revision          string               `json:"revision"`
	KeyID             string               `json:"key_id"`
	Credentials       []SnapshotCredential `json:"credentials"`
	Holders           []snapshot.Holder    `json:"holders"`
	RecoveryPublicKey string               `json:"recovery_public_key"`
}

// initiativeState is the current state in the database.
type initiativeState struct {
	row         sqlcdb.Initiative
	year        sqlcdb.SchoolYear
	credentials []sqlcdb.ListCredentialCiphertextsRow
	holders     []sqlcdb.ListInitiativeHoldersRow
}

func loadInitiative(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, id string) (initiativeState, error) {
	var st initiativeState
	var err error
	if st.row, err = initiatives.Load(ctx, q, by.SchoolID, id); err != nil {
		return st, err
	}
	if st.year, err = q.GetSchoolYear(ctx, sqlcdb.GetSchoolYearParams{ID: st.row.SchoolYearID, SchoolID: by.SchoolID}); err != nil {
		return st, fmt.Errorf("rotation: year: %w", err)
	}
	if st.row.Status == initiatives.StatusClosed || st.year.Status != years.StatusOpen {
		return st, initiatives.ErrInitiativeNotActive
	}
	if _, err := q.GetInitiativeGrant(ctx, sqlcdb.GetInitiativeGrantParams{InitiativeID: st.row.ID, UserID: by.UserID}); store.IsNotFound(err) {
		return st, snapshot.ErrNotHeld
	} else if err != nil {
		return st, fmt.Errorf("rotation: grant: %w", err)
	}
	if st.credentials, err = q.ListCredentialCiphertexts(ctx, st.row.ID); err != nil {
		return st, fmt.Errorf("rotation: credentials: %w", err)
	}
	if st.holders, err = q.ListInitiativeHolders(ctx, st.row.ID); err != nil {
		return st, fmt.Errorf("rotation: holders: %w", err)
	}
	return st, nil
}

func (st initiativeState) revision() string {
	var f snapshot.Fingerprint
	f.Add([]byte(st.row.ID), st.row.KeyID, st.row.WrappedKeyRecovery, st.year.RecoveryPublicKey)
	for _, c := range st.credentials {
		f.Add([]byte(c.ID), c.AiIDEnc, c.InitialPasswordEnc)
	}
	f.Add([]byte("holders"))
	for _, h := range st.holders {
		f.Add([]byte(h.ID), h.PublicKey, h.KeyAttestation, h.WrappedKey)
	}
	return f.Sum()
}

// SnapshotInitiative returns the snapshot; its audit row is committed first.
func (s *Service) SnapshotInitiative(ctx context.Context, by identity.Actor, id string) (InitiativeSnapshot, error) {
	var st initiativeState
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		var err error
		if st, err = loadInitiative(ctx, q, by, id); err != nil {
			return err
		}
		return s.audit(ctx, q, by, "initiative_key", "snapshot", st.year.ID, st.row.ID, len(st.credentials))
	})
	if err != nil {
		return InitiativeSnapshot{}, err
	}
	out := InitiativeSnapshot{
		Revision: st.revision(), KeyID: httpapi.B64(st.row.KeyID),
		Credentials: make([]SnapshotCredential, 0, len(st.credentials)), Holders: []snapshot.Holder{},
		RecoveryPublicKey: httpapi.B64(st.year.RecoveryPublicKey),
	}
	for _, c := range st.credentials {
		out.Credentials = append(out.Credentials, SnapshotCredential{
			ID: c.ID, AIIDEnc: httpapi.B64(c.AiIDEnc), InitialPasswordEnc: httpapi.OptB64(c.InitialPasswordEnc),
		})
	}
	for _, h := range st.holders {
		out.Holders = append(out.Holders, snapshot.Holder{UserID: h.ID, FirstName: h.FirstName, LastName: h.LastName, Role: h.Role,
			PublicKey: httpapi.B64(h.PublicKey), KeyAttestation: httpapi.OptB64(h.KeyAttestation)})
	}
	return out, nil
}

// InitiativeInput is the body of POST /keys/initiatives/{id}/rotate.
type InitiativeInput struct {
	Revision    *string `json:"revision"`
	KeyID       *string `json:"key_id"`
	Credentials []struct {
		ID                 string  `json:"id"`
		AIIDEnc            *string `json:"ai_id_enc"`
		AIIDIndex          *string `json:"ai_id_index"`
		InitialPasswordEnc *string `json:"initial_password_enc"`
	} `json:"credentials"`
	Holders []struct {
		UserID     string  `json:"user_id"`
		WrappedKey *string `json:"wrapped_key"`
	} `json:"holders"`
	WrappedKeyRecovery *string `json:"wrapped_key_recovery"`
}

// initiativeChange is a validated InitiativeInput.
type initiativeChange struct {
	revision    string
	keyID       []byte
	credentials []sqlcdb.ReencryptCredentialParams
	holders     []sqlcdb.SetGrantKeyParams
	recovery    []byte
}

func parseInitiative(in InitiativeInput) (initiativeChange, error) {
	f := httpapi.Fields{}
	var c initiativeChange
	if in.Revision == nil {
		f.Add("revision", "Required.")
	} else {
		c.revision = *in.Revision
	}
	c.keyID = snapshot.Field(f, "key_id", in.KeyID, snapshot.IsKeyID)
	c.recovery = snapshot.Field(f, "wrapped_key_recovery", in.WrappedKeyRecovery, envelope.ValidWrappedKey)
	indexes := snapshot.Unique{}
	for i, x := range in.Credentials {
		p := sqlcdb.ReencryptCredentialParams{
			ID:        x.ID,
			AiIDEnc:   snapshot.Field(f, snapshot.Item("credentials", i, "ai_id_enc"), x.AIIDEnc, snapshot.SealedWith(c.keyID)),
			AiIDIndex: snapshot.Field(f, snapshot.Item("credentials", i, "ai_id_index"), x.AIIDIndex, snapshot.Is32),
		}
		indexes.Check(f, snapshot.Item("credentials", i, "ai_id_index"), p.AiIDIndex)
		if x.InitialPasswordEnc != nil {
			p.InitialPasswordEnc = snapshot.Field(f, snapshot.Item("credentials", i, "initial_password_enc"), x.InitialPasswordEnc, snapshot.SealedWith(c.keyID))
		}
		c.credentials = append(c.credentials, p)
	}
	for i, x := range in.Holders {
		c.holders = append(c.holders, sqlcdb.SetGrantKeyParams{
			UserID: x.UserID, WrappedKey: snapshot.Field(f, snapshot.Item("holders", i, "wrapped_key"), x.WrappedKey, envelope.ValidWrappedKey),
		})
	}
	return c, f.Err()
}

// check compares the request with the current state.
func (c initiativeChange) check(st initiativeState) error {
	if c.revision != st.revision() {
		return snapshot.ErrStale
	}
	f := httpapi.Fields{}
	if bytes.Equal(c.keyID, st.row.KeyID) {
		f.Add("key_id", "Must be a new key.")
	}
	hasPassword := map[string]bool{}
	var want, got []string
	for _, x := range st.credentials {
		want = append(want, x.ID)
		hasPassword[x.ID] = x.InitialPasswordEnc != nil
	}
	for i, x := range c.credentials {
		got = append(got, x.ID)
		if hasPassword[x.ID] != (x.InitialPasswordEnc != nil) {
			f.Add(snapshot.Item("credentials", i, "initial_password_enc"), "Must be present exactly when the snapshot has it.")
		}
	}
	snapshot.SameIDs(f, "credentials", want, got)
	want, got = nil, nil
	for _, x := range st.holders {
		want = append(want, x.ID)
	}
	for _, x := range c.holders {
		got = append(got, x.UserID)
	}
	snapshot.SameIDs(f, "holders", want, got)
	return f.Err()
}

// RotateInitiative replaces the key of an initiative. Pseudonyms and
// passwords stay the same.
func (s *Service) RotateInitiative(ctx context.Context, by identity.Actor, id string, in InitiativeInput) (Result, error) {
	c, invalid := parseInitiative(in)
	check := func(q *sqlcdb.Queries) (initiativeState, error) {
		st, err := loadInitiative(ctx, q, by, id)
		if err != nil {
			return st, err
		}
		if invalid != nil {
			return st, invalid
		}
		return st, c.check(st)
	}
	after, err := s.around(ctx, by,
		func(q *sqlcdb.Queries) error { _, err := check(q); return err },
		func(q *sqlcdb.Queries) error {
			st, err := check(q)
			if err != nil {
				return err
			}
			return s.applyInitiative(ctx, q, by, st, c)
		})
	if err != nil {
		return Result{}, err
	}
	return Result{Records: len(c.credentials), Backup: after}, nil
}

func (s *Service) applyInitiative(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, st initiativeState, c initiativeChange) error {
	for _, p := range c.credentials {
		p.InitiativeID = st.row.ID
		if err := q.ReencryptCredential(ctx, p); err != nil {
			return fmt.Errorf("rotation: credential: %w", err)
		}
	}
	for _, h := range c.holders {
		sealed, err := years.SealEpoch(s.d.Keystore, st.year.ID, h.WrappedKey)
		if err != nil {
			return err
		}
		if err := q.SetGrantKey(ctx, sqlcdb.SetGrantKeyParams{WrappedKey: sealed, InitiativeID: st.row.ID, UserID: h.UserID}); err != nil {
			return fmt.Errorf("rotation: holder key: %w", err)
		}
	}
	sealed, err := years.SealEpoch(s.d.Keystore, st.year.ID, c.recovery)
	if err != nil {
		return err
	}
	if err := q.SetInitiativeKey(ctx, sqlcdb.SetInitiativeKeyParams{KeyID: c.keyID, WrappedKeyRecovery: sealed, ID: st.row.ID}); err != nil {
		return fmt.Errorf("rotation: initiative key: %w", err)
	}
	if err := q.ClearRotationNotices(ctx, sqlcdb.ClearRotationNoticesParams{
		SchoolID: by.SchoolID, Kind: kindInitiative, InitiativeID: st.row.ID,
	}); err != nil {
		return fmt.Errorf("rotation: clear notices: %w", err)
	}
	return s.audit(ctx, q, by, "initiative_key", "rotated", st.year.ID, st.row.ID, len(c.credentials))
}
