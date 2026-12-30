package rotation

import (
	"bytes"
	"context"
	"fmt"

	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/snapshot"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/years"
)

// SnapshotStudent is a student with the encrypted profile.
type SnapshotStudent struct {
	ID               string `json:"id"`
	EncryptedProfile string `json:"encrypted_profile"`
}

// SnapshotYear is an open year whose recovery key receives the registry key.
type SnapshotYear struct {
	ID                string `json:"id"`
	Label             string `json:"label"`
	RecoveryPublicKey string `json:"recovery_public_key"`
}

// RegistrySnapshot is everything encrypted with, or wrapped from, the
// registry key.
type RegistrySnapshot struct {
	Revision    string            `json:"revision"`
	Students    []SnapshotStudent `json:"students"`
	Holders     []snapshot.Holder `json:"holders"`
	SchoolYears []SnapshotYear    `json:"school_years"`
}

// registryState is the current state in the database.
type registryState struct {
	students []sqlcdb.ListAllStudentsRow
	holders  []sqlcdb.ListRegistryHoldersRow
	years    []sqlcdb.SchoolYear
}

func loadRegistry(ctx context.Context, q *sqlcdb.Queries, by identity.Actor) (registryState, error) {
	var st registryState
	if _, err := q.GetUserRegistryKey(ctx, by.UserID); store.IsNotFound(err) {
		return st, snapshot.ErrNotHeld
	} else if err != nil {
		return st, fmt.Errorf("rotation: registry key: %w", err)
	}
	var err error
	if st.students, err = q.ListAllStudents(ctx, by.SchoolID); err != nil {
		return st, fmt.Errorf("rotation: students: %w", err)
	}
	if st.holders, err = q.ListRegistryHolders(ctx, by.SchoolID); err != nil {
		return st, fmt.Errorf("rotation: holders: %w", err)
	}
	if st.years, err = q.ListOpenSchoolYears(ctx, by.SchoolID); err != nil {
		return st, fmt.Errorf("rotation: years: %w", err)
	}
	return st, nil
}

func (st registryState) revision() string {
	var f snapshot.Fingerprint
	for _, s := range st.students {
		f.Add([]byte(s.ID), s.EncryptedProfile)
	}
	f.Add([]byte("holders"))
	for _, h := range st.holders {
		f.Add([]byte(h.ID), h.PublicKey, h.KeyAttestation, h.WrappedKey)
	}
	f.Add([]byte("years"))
	for _, y := range st.years {
		f.Add([]byte(y.ID), y.RecoveryPublicKey, y.WrappedRegistryKeyRecovery)
	}
	return f.Sum()
}

// SnapshotRegistry returns the snapshot; its audit row is committed first.
func (s *Service) SnapshotRegistry(ctx context.Context, by identity.Actor) (RegistrySnapshot, error) {
	var st registryState
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		var err error
		if st, err = loadRegistry(ctx, q, by); err != nil {
			return err
		}
		return s.audit(ctx, q, by, "registry_key", "snapshot", "", "", len(st.students))
	})
	if err != nil {
		return RegistrySnapshot{}, err
	}
	out := RegistrySnapshot{
		Revision: st.revision(),
		Students: make([]SnapshotStudent, 0, len(st.students)), Holders: []snapshot.Holder{}, SchoolYears: []SnapshotYear{},
	}
	for _, x := range st.students {
		out.Students = append(out.Students, SnapshotStudent{ID: x.ID, EncryptedProfile: httpapi.B64(x.EncryptedProfile)})
	}
	for _, h := range st.holders {
		out.Holders = append(out.Holders, snapshot.Holder{UserID: h.ID, FirstName: h.FirstName, LastName: h.LastName, Role: h.Role,
			PublicKey: httpapi.B64(h.PublicKey), KeyAttestation: httpapi.OptB64(h.KeyAttestation)})
	}
	for _, y := range st.years {
		out.SchoolYears = append(out.SchoolYears, SnapshotYear{ID: y.ID, Label: y.Label, RecoveryPublicKey: httpapi.B64(y.RecoveryPublicKey)})
	}
	return out, nil
}

// RegistryInput is the body of POST /keys/registry/rotate.
type RegistryInput struct {
	Revision *string `json:"revision"`
	Students []struct {
		ID               string  `json:"id"`
		EncryptedProfile *string `json:"encrypted_profile"`
		LookupHMAC       *string `json:"lookup_hmac"`
	} `json:"students"`
	Holders []struct {
		UserID         string  `json:"user_id"`
		WrappedKey     *string `json:"wrapped_key"`
		KeyAttestation *string `json:"key_attestation"`
	} `json:"holders"`
	SchoolYears []struct {
		ID                 string  `json:"id"`
		WrappedRegistryKey *string `json:"wrapped_registry_key"`
	} `json:"school_years"`
}

// registryChange is a validated RegistryInput.
type registryChange struct {
	revision string
	students []sqlcdb.ReencryptStudentParams
	holders  []sqlcdb.SetKeyAttestationParams
	wrapped  [][]byte // by holder
	years    []sqlcdb.SetYearRegistryRecoveryParams
	keyID    []byte // of the new registry key; nil without students
}

func parseRegistry(in RegistryInput, schoolID string) (registryChange, error) {
	f := httpapi.Fields{}
	var c registryChange
	if in.Revision == nil {
		f.Add("revision", "Required.")
	} else {
		c.revision = *in.Revision
	}
	indexes := snapshot.Unique{}
	for i, x := range in.Students {
		p := sqlcdb.ReencryptStudentParams{ID: x.ID, SchoolID: schoolID}
		name := snapshot.Item("students", i, "encrypted_profile")
		p.EncryptedProfile = snapshot.Field(f, name, x.EncryptedProfile, envelope.ValidEnvelope)
		if id := envelope.KeyID(p.EncryptedProfile); c.keyID == nil {
			c.keyID = id
		} else if id != nil && !bytes.Equal(id, c.keyID) {
			f.Add(name, "Every profile must be encrypted with the same key.")
		}
		if x.LookupHMAC != nil {
			name := snapshot.Item("students", i, "lookup_hmac")
			p.LookupHmac = snapshot.Field(f, name, x.LookupHMAC, snapshot.Is32)
			indexes.Check(f, name, p.LookupHmac)
		}
		c.students = append(c.students, p)
	}
	for i, x := range in.Holders {
		c.wrapped = append(c.wrapped, snapshot.Field(f, snapshot.Item("holders", i, "wrapped_key"), x.WrappedKey, envelope.ValidWrappedKey))
		c.holders = append(c.holders, sqlcdb.SetKeyAttestationParams{
			ID: x.UserID, KeyAttestation: snapshot.Field(f, snapshot.Item("holders", i, "key_attestation"), x.KeyAttestation, snapshot.Is32),
		})
	}
	for i, x := range in.SchoolYears {
		c.years = append(c.years, sqlcdb.SetYearRegistryRecoveryParams{
			ID:                         x.ID,
			WrappedRegistryKeyRecovery: snapshot.Field(f, snapshot.Item("school_years", i, "wrapped_registry_key"), x.WrappedRegistryKey, envelope.ValidWrappedKey),
		})
	}
	return c, f.Err()
}

// check compares the request with the current state; the students in deleted
// are leaving and must not be in the request.
func (c registryChange) check(st registryState, deleted []string) error {
	if c.revision != st.revision() {
		return snapshot.ErrStale
	}
	f := httpapi.Fields{}
	var want, got []string
	leaving := make(map[string]bool, len(deleted))
	for _, id := range deleted {
		leaving[id] = true
	}
	for _, x := range st.students {
		if !leaving[x.ID] {
			want = append(want, x.ID)
		}
		if c.keyID != nil && bytes.Equal(envelope.KeyID(x.EncryptedProfile), c.keyID) {
			f.Add("students", "Must be encrypted with a new key.")
		}
	}
	for _, x := range c.students {
		got = append(got, x.ID)
	}
	snapshot.SameIDs(f, "students", want, got)
	want, got = nil, nil
	for _, x := range st.holders {
		want = append(want, x.ID)
	}
	for _, x := range c.holders {
		got = append(got, x.ID)
	}
	snapshot.SameIDs(f, "holders", want, got)
	want, got = nil, nil
	for _, x := range st.years {
		want = append(want, x.ID)
	}
	for _, x := range c.years {
		got = append(got, x.ID)
	}
	snapshot.SameIDs(f, "school_years", want, got)
	return f.Err()
}

// RotateRegistry replaces the registry key.
func (s *Service) RotateRegistry(ctx context.Context, by identity.Actor, in RegistryInput) (Result, error) {
	c, err := parseRegistry(in, by.SchoolID)
	if err != nil {
		return Result{}, err
	}
	check := func(q *sqlcdb.Queries) error {
		st, err := loadRegistry(ctx, q, by)
		if err != nil {
			return err
		}
		return c.check(st, nil)
	}
	after, err := s.around(ctx, by, check, func(q *sqlcdb.Queries) error {
		if err := check(q); err != nil {
			return err
		}
		return s.applyRegistry(ctx, q, by, c)
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Records: len(c.students), Backup: after}, nil
}

func (s *Service) applyRegistry(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, c registryChange) error {
	for _, p := range c.students {
		if err := q.ReencryptStudent(ctx, p); err != nil {
			return fmt.Errorf("rotation: student: %w", err)
		}
	}
	for i, h := range c.holders {
		if err := q.PutUserRegistryKey(ctx, sqlcdb.PutUserRegistryKeyParams{UserID: h.ID, SchoolID: by.SchoolID, WrappedKey: c.wrapped[i]}); err != nil {
			return fmt.Errorf("rotation: holder key: %w", err)
		}
		if err := q.SetKeyAttestation(ctx, h); err != nil {
			return fmt.Errorf("rotation: attestation: %w", err)
		}
	}
	for _, y := range c.years {
		sealed, err := years.SealEpoch(s.d.Keystore, y.ID, y.WrappedRegistryKeyRecovery)
		if err != nil {
			return err
		}
		if err := q.SetYearRegistryRecovery(ctx, sqlcdb.SetYearRegistryRecoveryParams{WrappedRegistryKeyRecovery: sealed, ID: y.ID}); err != nil {
			return fmt.Errorf("rotation: recovery key: %w", err)
		}
	}
	if err := q.ClearRotationNotices(ctx, sqlcdb.ClearRotationNoticesParams{SchoolID: by.SchoolID, Kind: kindRegistry}); err != nil {
		return fmt.Errorf("rotation: clear notices: %w", err)
	}
	return s.audit(ctx, q, by, "registry_key", "rotated", "", "", len(c.students))
}
