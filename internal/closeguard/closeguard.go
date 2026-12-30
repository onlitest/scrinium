// Package closeguard holds back the closing of the desktop app while the page
// shows something that would be lost (docs/specs/fetta-4.md §8.1).
package closeguard

import "sync"

// Guard decides whether the app may close. It is safe for concurrent use.
type Guard struct {
	ask func()

	mu     sync.Mutex
	held   bool
	asking bool
}

// New returns a guard that holds nothing back. ask shows the question to the
// user, whose choice comes back through Answer.
func New(ask func()) *Guard { return &Guard{ask: ask} }

// Hold starts or ends the protection.
func (g *Guard) Hold(held bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.held = held
}

// MayClose reports whether the app may close now. If not, it asks the user,
// unless a question is already open.
func (g *Guard) MayClose() bool {
	g.mu.Lock()
	if !g.held {
		g.mu.Unlock()
		return true
	}
	first := !g.asking
	g.asking = true
	g.mu.Unlock()
	if first {
		g.ask() // Without the lock: the answer may come from inside.
	}
	return false
}

// Answer records the choice of the user: with leave the protection ends.
func (g *Guard) Answer(leave bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.asking = false
	if leave {
		g.held = false
	}
}
