package apitest

// US-34: recovering the access with the recovery sheet (fetta-4 §5).

import (
	"net/http"
	"testing"
	"time"
)

// wantRecoveryDead checks that a recovery can no longer be used. The
// specification does not say whether a cancelled, used or expired recovery is
// unknown (404) or refused (403).
func wantRecoveryDead(t *testing.T, r *Response) {
	t.Helper()
	switch {
	case r.Status == http.StatusNotFound && r.Err().Error.Code == "not_found":
	case r.Status == http.StatusForbidden && r.Err().Error.Code == "recovery_failed":
	default:
		t.Errorf("status = %d %s, want 404 not_found or 403 recovery_failed", r.Status, r.Body)
	}
}

func TestUS34_ResetGivesBackTheSameAccount(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.addStudent("Rossini", "A1")
	ini, k := f.createInitiative()
	tc := f.holder("Adalgisa", "Bianchini", "teacher")
	f.grantAll(ini, k, tc)
	f.rotateRegistry() // gives the principal an attestation, which the reset clears
	tc.C.login(tc.P, "/")
	if f.user(f.UserID).KeyAttestation == nil {
		t.Fatal("no attestation before the reset")
	}

	c := f.E.newClient()
	id, m := c.proveRecovery(f.First)
	if len(m.Principals) != 1 || m.Principals[0].ID != f.UserID || m.Principals[0].Username != defaultUsername ||
		m.Principals[0].FirstName != principalFirst || m.Principals[0].LastName != principalLast {
		t.Errorf("principals = %+v", m.Principals)
	}
	if len(m.SchoolYears) != 1 || m.SchoolYears[0].Label != f.Year.Label || len(m.MissingYears) != 0 ||
		len(m.SchoolYears[0].Initiatives) != 1 || m.SchoolYears[0].Initiatives[0].Name != ini.Name {
		t.Errorf("material = %+v", m)
	}
	if m.Argon2.Salt == f.P.Argon2.Salt || len(unb64(t, m.Argon2.Salt)) != 16 {
		t.Errorf("argon2 = %+v, want a new salt", m.Argon2)
	}
	rec := c.prepareRecovery(id, m, "reset", f.UserID, defaultUsername, f.First)
	f.C.session()
	wantStatus(t, c.completeRecovery(id, rec), http.StatusNoContent)

	// Every session of the school is closed.
	wantSessionClosed(t, "the recovered user", f.C)
	wantSessionClosed(t, "a teacher", tc.C)
	// The old password and phone no longer work, the new ones do.
	wantError(t, f.E.tryLogin(f.P), http.StatusUnauthorized, "invalid_credentials")
	login := c.startLogin("/")
	ch := c.challenge(login, defaultUsername)
	wantStatus(t, ch, http.StatusOK)
	var params struct {
		Argon2 Argon2 `json:"argon2"`
	}
	ch.JSON(t, &params)
	if params.Argon2 != m.Argon2 {
		t.Errorf("login argon2 = %+v, want %+v", params.Argon2, m.Argon2)
	}
	c.login(rec.P, "/")
	if u := c.session().User; u.ID != f.UserID || u.FirstName != principalFirst || u.LastName != principalLast {
		t.Errorf("user = %+v, want the same account", u)
	}
	wantRegistryKey(t, c, rec.Priv, f.Registry)
	wantYearKeys(t, c, rec.Priv, f.First)
	wantInitiativeKeys(t, c, rec.Priv, map[string][]byte{ini.ID: k.Key})

	f.C = c
	if u := f.user(f.UserID); u.KeyAttestation != nil || !strIs(u.PublicKey, b64(rec.P.PublicKey)) || u.Status != "active" {
		t.Errorf("user after the reset = %+v", u)
	}
	// Nobody is revoked; the teacher gets back in as usual.
	tc.C.login(tc.P, "/")
	wantInitiativeKeys(t, tc.C, tc.Priv, map[string][]byte{ini.ID: k.Key})
	rows := f.E.auditRows()
	if countAudit(rows, "user", "revoked") != 0 {
		t.Error("a reset revoked somebody")
	}
	f.wantAfterContains(f.oneAudit("recovery", "completed"), "reset", f.UserID)
	f.assertLogsWithout(map[string][]byte{"auth secret": rec.P.AuthSecret, "last name": []byte(principalLast)})
	f.wantAuditOK()
}

func TestUS34_ResetUnlocksALockedAccount(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.E.lockByLogin(f.P)
	wantError(t, f.E.tryLogin(f.P), http.StatusLocked, "account_locked")
	c, _ := f.recover("reset", f.UserID, defaultUsername, f.First)
	f.C = c
	if u := f.user(f.UserID); u.Status != "active" || u.LockedUntil != nil {
		t.Errorf("user = %+v, want active", u)
	}
}

func TestUS34_TakeoverRevokesThePreviousPrincipalAtOnce(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.addStudent("Rossini", "A1")
	ini, k := f.createInitiative()
	tc := f.holder("Adalgisa", "Bianchini", "teacher")
	f.grantAll(ini, k, tc)
	history := f.E.auditRows()

	// The only principal: last_key_holder does not apply.
	c, rec := f.recover("takeover", f.UserID, "o.subentrini", f.First)
	wantSessionClosed(t, "the previous principal", f.C)
	wantSessionClosed(t, "a teacher", tc.C)
	wantError(t, f.E.tryLogin(f.P), http.StatusUnauthorized, "invalid_credentials")
	for _, table := range userTables {
		if n := f.E.userRows(table, f.UserID); n != 0 {
			t.Errorf("%s rows of the previous principal = %d, want 0", table, n)
		}
	}
	s := c.session()
	if s.User.ID == f.UserID || s.User.Role != "principal" || s.User.LastName != "Subentrini" || s.User.Username != "o.subentrini" {
		t.Errorf("new user = %+v", s.User)
	}
	wantRegistryKey(t, c, rec.Priv, f.Registry)
	wantYearKeys(t, c, rec.Priv, f.First)
	wantInitiativeKeys(t, c, rec.Priv, map[string][]byte{ini.ID: k.Key})

	old := f.UserID
	f.C, f.P, f.UserPriv = c, rec.P, rec.Priv
	if u := f.user(old); u.Status != "revoked" || !strIs(u.Username, defaultUsername) && u.Username != nil {
		t.Errorf("previous principal = %+v, want revoked", u)
	}
	// Students, initiatives and the enabled teachers stay as they were.
	if got := f.getInitiative(ini.ID); got.Status != "active" || got.CreatedBy != old {
		t.Errorf("initiative = %+v", got)
	}
	if n := len(c.listStudents(f.Year.ID, nil)); n != 1 {
		t.Errorf("students = %d, want 1", n)
	}
	f.mustGrantOf(ini.ID, tc.ID)
	if g := f.mustGrantOf(ini.ID, s.User.ID); g.Role != "principal" {
		t.Errorf("grant of the new principal = %+v", g)
	}
	tc.C.login(tc.P, "/")
	wantInitiativeKeys(t, tc.C, tc.Priv, map[string][]byte{ini.ID: k.Key})

	// The history keeps the operations of both.
	rows := f.E.auditRows()
	for i, r := range history {
		if string(rows[i].Hash) != string(r.Hash) {
			t.Fatalf("audit row %d changed", r.Seq)
		}
	}
	f.wantAfterContains(f.oneAudit("recovery", "completed"), "takeover", old)
	f.wantRecordHMAC(f.oneAudit("user", "revoked"), old)
	if n := countAudit(rows, "user", "activated"); n != countAudit(history, "user", "activated")+1 {
		t.Errorf("user/activated rows = %d, want one more", n)
	}
	f.assertLogsWithout(map[string][]byte{"last name": []byte("Subentrini")})
	f.wantAuditOK()

	// The keys the previous principal had should be rotated.
	keys := c.keyList()
	if len(keys.Registry.SuggestedBy) != 1 || keys.Registry.SuggestedBy[0].LastName != principalLast ||
		len(keys.Initiatives) != 1 || len(keys.Initiatives[0].SuggestedBy) != 1 || !keys.Initiatives[0].Held {
		t.Errorf("keys = %+v, want a notice for the registry and the initiative", keys)
	}
}

// Only the principal that was chosen is replaced.
func TestUS34_TakeoverLeavesOtherPrincipals(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	ds := f.holder("Bruno", "Abatelli", "principal")
	f.newTeacher("Adalgisa", "Bianchini")
	f.invite("Carla", "Cortesi", "principal")
	c := f.E.newClient()
	id, m := c.proveRecovery(f.First)
	if len(m.Principals) != 2 {
		t.Errorf("principals = %+v, want the two active ones", m.Principals)
	}
	rec := c.prepareRecovery(id, m, "takeover", ds.ID, "o.subentrini", f.First)
	wantStatus(t, c.completeRecovery(id, rec), http.StatusNoContent)
	f.C.login(f.P, "/")
	if u := f.user(ds.ID); u.Status != "revoked" {
		t.Errorf("replaced principal = %s, want revoked", u.Status)
	}
	if u := f.user(f.UserID); u.Status != "active" || !u.HasRegistryKey {
		t.Errorf("other principal = %+v, want untouched", u)
	}
}

func TestUS34_TakeoverUsernameTaken(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	c := f.E.newClient()
	id, m := c.proveRecovery(f.First)
	rec := c.prepareRecovery(id, m, "takeover", f.UserID, defaultUsername, f.First)
	dump := f.E.stateDump()
	wantError(t, c.completeRecovery(id, rec), http.StatusConflict, "username_taken")
	f.E.wantUnchanged("username_taken", dump)
	f.C.session()
	// Another username is enough to go on.
	rec.Body["username"], rec.P.Username = "o.subentrini", "o.subentrini"
	wantStatus(t, c.completeRecovery(id, rec), http.StatusNoContent)
	c.login(rec.P, "/")
}

func TestUS34_WrongAnswerCancelsTheRecovery(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	for name, answers := range map[string][]map[string]any{
		"wrong":   {{"school_year_id": f.Year.ID, "answer": b64(randBytes(t, 32))}},
		"missing": {},
	} {
		c := f.E.newClient()
		s := c.startRecovery(f.First)
		before := countAudit(f.E.auditRows(), "recovery", "failed")
		wantError(t, c.Post(recoveryStep(s.RecoveryID, "prove"), map[string]any{"answers": answers}), http.StatusForbidden, "recovery_failed")
		if n := countAudit(f.E.auditRows(), "recovery", "failed"); n != before+1 {
			t.Errorf("%s: recovery/failed rows = %d, want %d", name, n, before+1)
		}
		// The right answer comes too late.
		wantRecoveryDead(t, c.Post(recoveryStep(s.RecoveryID, "prove"), s.answers(t, f.First)))
		wantRecoveryDead(t, c.Post(recoveryStep(s.RecoveryID, "totp"), map[string]any{"username": defaultUsername}))
	}
	f.wantAuditOK()
}

func TestUS34_AnswersOfAnotherRecoveryAreRefused(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	c := f.E.newClient()
	first, second := c.startRecovery(f.First), c.startRecovery(f.First)
	wantError(t, c.Post(recoveryStep(second.RecoveryID, "prove"), first.answers(t, f.First)), http.StatusForbidden, "recovery_failed")
}

func TestUS34_RecoveryWorksOnce(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	c := f.E.newClient()
	id, m := c.proveRecovery(f.First)
	rec := c.prepareRecovery(id, m, "reset", f.UserID, defaultUsername, f.First)
	wantStatus(t, c.completeRecovery(id, rec), http.StatusNoContent)
	dump := f.E.stateDump()
	f.E.Advance(30 * time.Second)
	wantRecoveryDead(t, c.completeRecovery(id, rec))
	f.E.wantUnchanged("second complete", dump)
}

func TestUS34_RecoveryLastsThirtyMinutes(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	c := f.E.newClient()
	s := c.startRecovery(f.First)
	f.E.Advance(31 * time.Minute)
	wantRecoveryDead(t, c.Post(recoveryStep(s.RecoveryID, "prove"), s.answers(t, f.First)))

	id, m := c.proveRecovery(f.First)
	rec := c.prepareRecovery(id, m, "reset", f.UserID, defaultUsername, f.First)
	f.E.Advance(31 * time.Minute)
	wantRecoveryDead(t, c.completeRecovery(id, rec))

	id, m = c.proveRecovery(f.First)
	f.E.Advance(29 * time.Minute)
	rec = c.prepareRecovery(id, m, "reset", f.UserID, defaultUsername, f.First)
	wantStatus(t, c.completeRecovery(id, rec), http.StatusNoContent)
}

func TestUS34_NothingWithoutTheProof(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	c := f.E.newClient()
	s := c.startRecovery(f.First)
	wantError(t, c.Post(recoveryStep(s.RecoveryID, "totp"), map[string]any{"username": defaultUsername}), http.StatusForbidden, "recovery_failed")
	s = c.startRecovery(f.First)
	dump := f.E.stateDump()
	wantError(t, c.Post(recoveryStep(s.RecoveryID, "complete"), map[string]any{
		"mode": "reset", "user_id": f.UserID, "auth_secret": b64(newAuthSecret(t)), "public_key": b64(genP256(t).PublicKey().Bytes()),
		"encrypted_private_key": b64(newEnvelope(t)), "totp_code": "123456", "wrapped_registry_key": b64(newWrappedKey(t)),
		"school_years": []map[string]any{{"id": f.Year.ID, "wrapped_year_key": b64(newWrappedKey(t))}},
		"initiatives":  []map[string]any{},
	}), http.StatusForbidden, "recovery_failed")
	f.E.wantUnchanged("complete before prove", dump)
	for _, step := range []string{"prove", "totp"} {
		body := map[string]any{"username": defaultUsername, "answers": []map[string]any{}}
		wantRecoveryDead(t, c.Post(recoveryStep(b64(randBytes(t, 16)), step), body))
	}
}

func TestUS34_UnknownOrInvalidRecoveryKeys(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	c := f.E.newClient()
	known, unknown := f.YearKeys.RecoveryPublicKey, genP256(t).PublicKey().Bytes()
	wantError(t, c.Post(recoveriesPath, publicKeysBody(unknown)), http.StatusNotFound, "unknown_recovery_key")
	wantError(t, c.Post(recoveriesPath, publicKeysBody(known, unknown)), http.StatusNotFound, "unknown_recovery_key")
	// The public key of an account is not a recovery key.
	wantError(t, c.Post(recoveriesPath, publicKeysBody(f.P.PublicKey)), http.StatusNotFound, "unknown_recovery_key")
	for name, body := range map[string]map[string]any{
		"missing": {}, "none": publicKeysBody(), "short": publicKeysBody(known[:64]),
		"six": publicKeysBody(known, unknown, unknown, unknown, unknown, unknown),
	} {
		t.Run(name, func(t *testing.T) {
			wantFieldPrefix(t, c.Post(recoveriesPath, body), "recovery_public_keys")
		})
	}
}

func TestUS34_RefusedCompletionsChangeNothing(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.createInitiative()
	tc := f.newTeacher("Adalgisa", "Bianchini")
	c := f.E.newClient()
	id, m := c.proveRecovery(f.First)
	rec := c.prepareRecovery(id, m, "reset", f.UserID, defaultUsername, f.First)
	dump := f.E.stateDump()
	years, inis := entries(rec.Body, "school_years"), entries(rec.Body, "initiatives")
	extra := map[string]any{"id": newUUID(t), "wrapped_key": b64(newWrappedKey(t))}
	extraYear := map[string]any{"id": newUUID(t), "wrapped_year_key": b64(newWrappedKey(t))}
	for _, bad := range []struct {
		name, field string
		value       any
	}{
		{"initiative missing", "initiatives", []map[string]any{}},
		{"unknown initiative", "initiatives", []map[string]any{inis[0], extra}},
		{"initiative twice", "initiatives", []map[string]any{inis[0], inis[0]}},
		{"year missing", "school_years", []map[string]any{}},
		{"unknown year", "school_years", []map[string]any{years[0], extraYear}},
		{"unknown mode", "mode", "altro"},
		{"short secret", "auth_secret", b64(randBytes(t, 31))},
		{"short public key", "public_key", b64(randBytes(t, 64))},
		{"short registry key", "wrapped_registry_key", b64(randBytes(t, 125))},
	} {
		good := rec.Body[bad.field]
		rec.Body[bad.field] = bad.value
		r := c.completeRecovery(id, rec)
		if r.Status != http.StatusBadRequest || r.Err().Error.Code != "invalid_request" {
			t.Errorf("%s: %d %s, want 400 invalid_request", bad.name, r.Status, r.Body)
		}
		rec.Body[bad.field] = good
	}
	// A teacher cannot be recovered with the sheet.
	rec.Body["user_id"] = tc.ID
	if r := c.completeRecovery(id, rec); r.Status < 400 || r.Status >= 500 {
		t.Errorf("reset of a teacher = %d, want a refusal", r.Status)
	}
	rec.Body["user_id"] = f.UserID
	rec.Body["totp_code"] = wrongTOTP(t, rec.P.TOTPSecret, f.E.Now())
	wantError(t, c.Post(recoveryStep(id, "complete"), rec.Body), http.StatusBadRequest, "invalid_totp")

	f.E.wantUnchanged("refused completions", dump)
	f.C.session()
	tc.C.session()
	if n := countAudit(f.E.auditRows(), "recovery", "completed"); n != 0 {
		t.Errorf("recovery/completed rows = %d, want 0", n)
	}
	wantStatus(t, c.completeRecovery(id, rec), http.StatusNoContent)
}

func TestUS34_StaleSnapshotWhenInitiativesChange(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.createInitiative()
	c := f.E.newClient()
	id, m := c.proveRecovery(f.First)
	rec := c.prepareRecovery(id, m, "reset", f.UserID, defaultUsername, f.First)
	f.createInitiative(withField("name", "Creata nel frattempo"))
	dump := f.E.stateDump()
	wantError(t, c.completeRecovery(id, rec), http.StatusConflict, "stale_snapshot")
	f.E.wantUnchanged("stale recovery", dump)
	f.C.session()
}

func TestUS34_MissingYears(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	i1, k1 := f.createInitiative(expiring("2027-08-31"))
	second := f.openSecond()
	i2, k2 := f.initiativeIn(second, "Iniziativa del secondo anno", "2028-06-30")

	// With both sheets nothing is missing; with one the other year is named.
	c := f.E.newClient()
	s := c.startRecovery(f.First, second)
	wantError(t, c.Post(recoveryStep(s.RecoveryID, "prove"), s.answers(t, f.First)), http.StatusForbidden, "recovery_failed")
	id, m := c.proveRecovery(f.First)
	if !equalStrings(m.MissingYears, []string{second.Year.Label}) || len(m.SchoolYears) != 1 {
		t.Errorf("missing_years = %v, years = %d", m.MissingYears, len(m.SchoolYears))
	}
	rec := c.prepareRecovery(id, m, "reset", f.UserID, defaultUsername, f.First)
	wantStatus(t, c.completeRecovery(id, rec), http.StatusNoContent)
	c.login(rec.P, "/")
	wantYearKeys(t, c, rec.Priv, f.First)
	wantInitiativeKeys(t, c, rec.Priv, map[string][]byte{i1.ID: k1.Key})

	// The other year stays recoverable with its sheet.
	c = f.E.newClient()
	id, m = c.proveRecovery(second, f.First)
	if len(m.MissingYears) != 0 || len(m.SchoolYears) != 2 {
		t.Errorf("material = %+v, want both years", m)
	}
	rec = c.prepareRecovery(id, m, "reset", f.UserID, defaultUsername, f.First, second)
	wantStatus(t, c.completeRecovery(id, rec), http.StatusNoContent)
	c.login(rec.P, "/")
	wantRegistryKey(t, c, rec.Priv, f.Registry)
	wantYearKeys(t, c, rec.Priv, f.First, second)
	wantInitiativeKeys(t, c, rec.Priv, map[string][]byte{i1.ID: k1.Key, i2.ID: k2.Key})
}
