package app

import (
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
)

// gate is the application's HTTP handler: it forwards to the current router
// and can hold the requests while the router is replaced. It implements
// chi.Routes, so the routes can be listed as on the router itself.
type gate struct {
	mu      sync.Mutex
	changed *sync.Cond
	router  chi.Router
	active  int
	paused  bool
}

func newGate() *gate {
	g := &gate{}
	g.changed = sync.NewCond(&g.mu)
	return g
}

// ServeHTTP implements http.Handler.
func (g *gate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	for g.paused {
		g.changed.Wait()
	}
	g.active++
	h := g.router
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		g.active--
		g.changed.Broadcast()
		g.mu.Unlock()
	}()
	h.ServeHTTP(w, r)
}

// serve makes h the current router.
func (g *gate) serve(h chi.Router) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.router = h
}

// pause holds the new requests and waits until the caller's own request is
// the only one in progress.
func (g *gate) pause(timeout time.Duration) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.paused {
		return errors.New("app: already paused")
	}
	g.paused = true
	expired := false
	t := time.AfterFunc(timeout, func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		expired = true
		g.changed.Broadcast()
	})
	defer t.Stop()
	for g.active > 1 {
		if expired {
			g.paused = false
			g.changed.Broadcast()
			return errors.New("app: other requests are still in progress")
		}
		g.changed.Wait()
	}
	return nil
}

// resume lets the held requests through.
func (g *gate) resume() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.paused = false
	g.changed.Broadcast()
}

func (g *gate) current() chi.Router {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.router
}

// Routes implements chi.Routes.
func (g *gate) Routes() []chi.Route { return g.current().Routes() }

// Middlewares implements chi.Routes.
func (g *gate) Middlewares() chi.Middlewares { return g.current().Middlewares() }

// Match implements chi.Routes.
func (g *gate) Match(ctx *chi.Context, method, path string) bool {
	return g.current().Match(ctx, method, path)
}

// Find implements chi.Routes.
func (g *gate) Find(ctx *chi.Context, method, path string) string {
	return g.current().Find(ctx, method, path)
}
