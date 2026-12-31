// Package app wires configuration, database, keystore and every module into
// the HTTP handler. It is shared by the school server (cmd/scrinium-server)
// and the desktop app (desktop/), and it is the only package that knows all
// the modules.
package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/anchoring"
	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/auth"
	"github.com/onlitest/scrinium/internal/backup"
	"github.com/onlitest/scrinium/internal/compliance"
	"github.com/onlitest/scrinium/internal/config"
	"github.com/onlitest/scrinium/internal/consultations"
	"github.com/onlitest/scrinium/internal/credentials"
	"github.com/onlitest/scrinium/internal/device"
	"github.com/onlitest/scrinium/internal/grants"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/idp"
	"github.com/onlitest/scrinium/internal/initiatives"
	"github.com/onlitest/scrinium/internal/inproc"
	"github.com/onlitest/scrinium/internal/integrity"
	"github.com/onlitest/scrinium/internal/keystore"
	"github.com/onlitest/scrinium/internal/lifecycle"
	"github.com/onlitest/scrinium/internal/ots"
	"github.com/onlitest/scrinium/internal/recovery"
	"github.com/onlitest/scrinium/internal/register"
	"github.com/onlitest/scrinium/internal/restore"
	"github.com/onlitest/scrinium/internal/rotation"
	"github.com/onlitest/scrinium/internal/school"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/students"
	"github.com/onlitest/scrinium/internal/updates"
	"github.com/onlitest/scrinium/internal/users"
	"github.com/onlitest/scrinium/internal/web"
	"github.com/onlitest/scrinium/internal/years"
)

// Version is set at build time with -ldflags.
var Version = "dev"

// wire builds the modules and the router on an open database.
func (a *App) wire(ctx context.Context, cfg config.Config, st *store.Store, ks keystore.Keystore) (*runtime, error) {
	clk := cfg.Clock
	auditLog, err := audit.New(ks, clk)
	if err != nil {
		return nil, err
	}
	argon := users.Argon2Params{
		MemoryKiB: cfg.Argon2MemoryKiB, Iterations: cfg.Argon2Iterations, Parallelism: cfg.Argon2Parallelism,
	}

	embedded := cfg.OIDCIssuer == ""
	issuer, clientSecret := cfg.OIDCIssuer, cfg.OIDCClientSecret
	accountIssuer := issuer
	if embedded {
		issuer, accountIssuer = idp.Issuer(cfg.PublicURL), idp.AccountIssuer
		if clientSecret == "" {
			// Provider and Relying Party live in the same process: a fresh
			// secret at every start is enough.
			b := make([]byte, 32)
			if _, err := rand.Read(b); err != nil {
				return nil, fmt.Errorf("app: random: %w", err)
			}
			clientSecret = httpapi.B64(b)
		}
	} else if clientSecret == "" {
		return nil, errors.New("app: SCRINIUM_OIDC_CLIENT_SECRET is required with an external provider")
	}

	userSvc, err := users.New(users.Deps{
		Store: st, Audit: auditLog, Clock: clk, Keystore: ks, Argon2: argon, OIDCIssuer: accountIssuer,
	})
	if err != nil {
		return nil, err
	}
	schoolSvc := school.New(st, auditLog, clk, userSvc)
	grantSvc := grants.New(grants.Deps{Store: st, Audit: auditLog, Clock: clk, Keystore: ks})
	yearSvc := years.New(years.Deps{Store: st, Audit: auditLog, Clock: clk, Keystore: ks, Users: userSvc, Grants: grantSvc})
	studentSvc := students.New(students.Deps{Store: st, Audit: auditLog, Clock: clk})
	initiativeSvc := initiatives.New(initiatives.Deps{Store: st, Audit: auditLog, Clock: clk, Keystore: ks, Grants: grantSvc})
	recorder := consultations.New(auditLog, clk, userSvc)
	credentialSvc := credentials.New(credentials.Deps{
		Store: st, Audit: auditLog, Clock: clk, Consultations: recorder, Grants: grantSvc,
	})
	lookupSvc := consultations.NewService(consultations.Deps{
		Store: st, Clock: clk, Users: userSvc, Grants: grantSvc, Recorder: recorder,
	})
	backupSvc := backup.New(backup.Deps{
		Store: st, Audit: auditLog, Clock: clk, Keystore: ks, Folder: cfg.BackupDir, Managed: cfg.BackupFolderManaged(),
		WorkDir: filepath.Join(cfg.DataDir, "backup-work"), AppVersion: cfg.Version,
	})
	restoreSvc, err := restore.New(restore.Deps{
		Store: st, Clock: clk, KeystoreKind: cfg.Keystore, Dir: filepath.Join(cfg.DataDir, "restore"),
		DBPath: cfg.DBDSN, Swap: a.swap,
	})
	if err != nil {
		return nil, err
	}
	recoverySvc := recovery.New(recovery.Deps{Store: st, Audit: auditLog, Clock: clk, Keystore: ks, Users: userSvc})
	rotationSvc := rotation.New(rotation.Deps{Store: st, Audit: auditLog, Clock: clk, Keystore: ks, Backups: backupSvc})
	otsClient := ots.NewClient(cfg.OTSCalendars, cfg.BitcoinExplorers, nil)
	anchoringSvc := anchoring.New(anchoring.Deps{
		Store: st, Audit: auditLog, Clock: clk, Client: otsClient, Available: len(cfg.OTSCalendars) > 0,
	})
	integritySvc := integrity.New(integrity.Deps{Store: st, Audit: auditLog, Clock: clk, Anchoring: anchoringSvc, Client: otsClient})
	registerSvc := register.New(st, auditLog, clk)
	updateSvc := updates.New(updates.Deps{Store: st, Audit: auditLog, Clock: clk, URL: cfg.UpdatesURL, Version: cfg.Version})
	lifecycleSvc := lifecycle.New(lifecycle.Deps{
		Store: st, Audit: auditLog, Clock: clk, Keystore: ks, Backups: backupSvc, Anchors: anchoringSvc,
	})
	// Complete the closings interrupted between the deletion and the
	// destruction of the epoch key, also in a restored database. A keystore
	// that does not answer must not stop the application: Run tries again.
	if err := lifecycleSvc.Finish(ctx); err != nil {
		slog.ErrorContext(ctx, "closing of a school year not completed", "err", err)
	}
	if err := st.Truncate(ctx); err != nil {
		slog.ErrorContext(ctx, "write-ahead log not emptied", "err", err)
	}
	// Expire what matured while the application was closed (spec fetta-2
	// §4.4); requests under /initiatives, /credentials and /consultations
	// repeat the check.
	if err := initiativeSvc.ExpireDue(ctx); err != nil {
		return nil, err
	}

	var provider *idp.Provider
	httpClient := &http.Client{Timeout: 15 * time.Second}
	transport := &inproc.Transport{}
	if embedded {
		provider, err = idp.New(idp.Deps{
			Store: st, Audit: auditLog, Clock: clk, Keystore: ks, Users: userSvc, PublicURL: cfg.PublicURL,
			ClientID: cfg.OIDCClientID, ClientSecret: clientSecret, Argon2: argon,
		})
		if err != nil {
			return nil, err
		}
		// The Relying Party reaches the embedded provider in-process.
		httpClient = &http.Client{Transport: transport, Timeout: 15 * time.Second}
	}
	authSvc := auth.New(auth.Deps{
		Store: st, Audit: auditLog, Clock: clk, Users: userSvc, Schools: schoolSvc,
		Issuer: issuer, AccountIssuer: accountIssuer, ClientID: cfg.OIDCClientID, ClientSecret: clientSecret,
		RedirectURI: cfg.PublicURL + "/auth/callback", HTTPClient: httpClient,
		MFAAMR: cfg.OIDCMFAAMR, Device: device.Describer(cfg.Mode, cfg.TrustedProxies),
	})

	var router chi.Router
	complianceSvc := compliance.New(compliance.Deps{
		Store: st, Audit: auditLog, Clock: clk, Anchoring: anchoringSvc, Router: func() chi.Routes { return router },
		Version: cfg.Version, Desktop: cfg.Mode == config.ModeDesktop, ExternalIdP: !embedded,
	})
	router = httpapi.NewRouter(httpapi.Deps{
		DB: st, Static: web.FS(), Version: cfg.Version,
		Routes: func(r chi.Router) {
			authSvc.Routes(r)
			if provider != nil {
				provider.Routes(r)
			}
		},
		API: func(r chi.Router) {
			schoolHandler := school.NewHandler(schoolSvc)
			schoolHandler.Routes(r)
			userHandler := users.NewHandler(userSvc)
			userHandler.Routes(r)
			restore.NewHandler(restoreSvc).Routes(r)
			recoveryHandler := recovery.NewHandler(recoverySvc)
			recoveryHandler.Routes(r)
			r.Group(func(r chi.Router) {
				r.Use(authSvc.RequireSession)
				schoolHandler.ProfileRoutes(r)
				userHandler.PasswordRoutes(r)
				years.NewHandler(yearSvc).Routes(r)
				students.NewHandler(studentSvc).Routes(r)
				register.NewHandler(registerSvc).Routes(r)
				integrity.NewHandler(integritySvc).Routes(r)
				anchoring.NewHandler(anchoringSvc).Routes(r)
				updates.NewHandler(updateSvc).Routes(r)
				backup.NewHandler(backupSvc).Routes(r)
				recoveryHandler.SheetRoutes(r)
				r.Group(func(r chi.Router) {
					r.Use(initiativeSvc.CheckExpiry)
					// A revocation depends on which initiatives are in use.
					userHandler.AdminRoutes(r)
					initiatives.NewHandler(initiativeSvc).Routes(r)
					grants.NewHandler(grantSvc).Routes(r)
					credentials.NewHandler(credentialSvc).Routes(r)
					consultations.NewHandler(lookupSvc).Routes(r)
					rotation.NewHandler(rotationSvc).Routes(r)
					lifecycle.NewHandler(lifecycleSvc).Routes(r)
					compliance.NewHandler(complianceSvc).Routes(r)
				})
			})
		},
	})
	transport.SetHandler(router)
	return &runtime{store: st, router: router, backups: backupSvc, closings: lifecycleSvc, anchors: anchoringSvc, updates: updateSvc, restores: restoreSvc}, nil
}
