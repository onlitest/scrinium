package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/anchoring"
	"github.com/onlitest/scrinium/internal/backup"
	"github.com/onlitest/scrinium/internal/config"
	"github.com/onlitest/scrinium/internal/keystore"
	"github.com/onlitest/scrinium/internal/lifecycle"
	"github.com/onlitest/scrinium/internal/restore"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/updates"
)

// backupInterval is how often the automatic backup checks whether today's is
// still to be made.
const backupInterval = time.Hour

// closingInterval is how often the pending closings of a year are tried
// again.
const closingInterval = time.Hour

// anchoringInterval is how often today's anchor, the queue and the pending
// proofs are tried again.
const anchoringInterval = time.Hour

// updatesInterval is how often the application checks whether it is time to
// look for a new version.
const updatesInterval = time.Hour

// swapTimeout is how long a restore waits for the requests in progress.
const swapTimeout = 30 * time.Second

// App is the application, ready to serve requests. Handler stays the same for
// its whole life, also when a restore replaces the database behind it.
type App struct {
	Config  config.Config
	Handler http.Handler

	gate *gate
	// keystores keeps the opened keystores, so that the volatile one survives
	// a restore. It is used only while starting and swapping.
	keystores map[string]keystore.Keystore

	mu      sync.Mutex // guards current
	current *runtime
}

// runtime is everything built on an open database.
type runtime struct {
	store    *store.Store
	router   chi.Router
	backups  *backup.Service
	closings *lifecycle.Service
	anchors  *anchoring.Service
	updates  *updates.Service
	restores *restore.Service
	stop     func() // stops the background work and closes the database
}

// New opens the database, applies the migrations, opens the keystore bound to
// the database (checking its keys), builds the HTTP handler with every module
// and starts the background work.
func New(ctx context.Context, cfg config.Config) (*App, error) {
	if err := cfg.ApplyDefaults(); err != nil {
		return nil, err
	}
	if cfg.Version == "" {
		cfg.Version = Version
	}
	a := &App{Config: cfg, gate: newGate(), keystores: map[string]keystore.Keystore{}}
	a.Handler = a.gate
	if cfg.DBDriver == "sqlite" {
		if err := restore.Resume(ctx, a.openKeystoreKind, cfg.DBDSN); err != nil {
			return nil, err
		}
	}
	// Copies left by an interrupted backup.
	os.RemoveAll(filepath.Join(cfg.DataDir, "backup-work"))
	if err := a.open(ctx); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *App) openKeystoreKind(kind string) (keystore.Keystore, error) {
	if ks, ok := a.keystores[kind]; ok {
		return ks, nil
	}
	ks, err := keystore.Open(kind, a.Config.DataDir)
	if err == nil {
		a.keystores[kind] = ks
	}
	return ks, err
}

// open builds the runtime on the configured database and serves it.
func (a *App) open(ctx context.Context) error {
	cfg := a.Config
	st, err := store.Open(ctx, cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return err
	}
	// The database decides which keystore holds its keys.
	ks, err := openKeystore(ctx, &cfg, st, a.openKeystoreKind)
	if err != nil {
		st.Close()
		return err
	}
	rt, err := a.wire(ctx, cfg, st, ks)
	if err != nil {
		st.Close()
		return err
	}
	background, cancel := context.WithCancel(context.Background())
	var tasks sync.WaitGroup
	tasks.Go(func() { rt.backups.Run(background, backupInterval) })
	tasks.Go(func() { rt.closings.Run(background, closingInterval) })
	tasks.Go(func() { rt.anchors.Run(background, anchoringInterval) })
	tasks.Go(func() { rt.updates.Run(background, updatesInterval) })
	rt.stop = sync.OnceFunc(func() {
		cancel()
		tasks.Wait()
		st.Close()
	})
	a.Config = cfg
	a.current = rt
	a.gate.serve(rt.router)
	return nil
}

// swap installs a restored database (restore.Swap). It is called by a request,
// which must be the only one in progress.
func (a *App) swap(ctx context.Context, prepared string, keys map[string][]byte) error {
	// Once started, the client going away must not interrupt it.
	ctx = context.WithoutCancel(ctx)
	if err := a.gate.pause(swapTimeout); err != nil {
		return err
	}
	defer a.gate.resume()
	a.mu.Lock()
	defer a.mu.Unlock()

	ks, err := a.openKeystoreKind(a.Config.Keystore)
	if err != nil {
		return err
	}
	a.current.stop()
	err = restore.Install(ks, a.Config.DBDSN, prepared, keys, func() error { return a.open(ctx) })
	if err != nil {
		// The previous database is back in place: serve it again.
		return errors.Join(err, a.open(ctx))
	}
	return nil
}

// Close stops the background work and releases the resources.
func (a *App) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.current.stop()
	a.current.restores.Close()
	return nil
}
