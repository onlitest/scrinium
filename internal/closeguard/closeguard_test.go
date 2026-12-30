package closeguard_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/onlitest/scrinium/internal/closeguard"
)

// Spec: docs/specs/fetta-4.md §8.1, «Uscire prima di aver verificato il foglio».

// scene is a guard with the number of questions asked.
type scene struct {
	*closeguard.Guard
	t     *testing.T
	asked atomic.Int32
}

func newScene(t *testing.T) *scene {
	s := &scene{t: t}
	s.Guard = closeguard.New(func() { s.asked.Add(1) })
	return s
}

// closes tries to close and checks the answer and the questions asked so far.
func (s *scene) closes(want bool, asked int32) {
	s.t.Helper()
	if got := s.MayClose(); got != want {
		s.t.Errorf("MayClose() = %v, want %v", got, want)
	}
	if n := s.asked.Load(); n != asked {
		s.t.Errorf("questions = %d, want %d", n, asked)
	}
}

func TestNotHeldClosesWithoutAsking(t *testing.T) {
	s := newScene(t)
	s.closes(true, 0)
	s.Hold(false)
	s.closes(true, 0)
	s.Hold(true)
	s.Hold(false)
	s.closes(true, 0)
}

func TestHoldDoesNotAskByItself(t *testing.T) {
	s := newScene(t)
	s.Hold(true)
	if n := s.asked.Load(); n != 0 {
		t.Errorf("questions = %d before closing, want 0", n)
	}
}

func TestHeldAsksOnceUntilTheAnswer(t *testing.T) {
	s := newScene(t)
	s.Hold(true)
	s.closes(false, 1)
	s.closes(false, 1)
	s.closes(false, 1)
}

func TestStayKeepsTheProtection(t *testing.T) {
	s := newScene(t)
	s.Hold(true)
	s.closes(false, 1)
	s.Answer(false)
	s.closes(false, 2)
	s.closes(false, 2)
	s.Answer(false)
	s.closes(false, 3)
}

func TestLeaveDropsTheProtection(t *testing.T) {
	s := newScene(t)
	s.Hold(true)
	s.closes(false, 1)
	s.Answer(true)
	s.closes(true, 1)
	s.closes(true, 1)
}

func TestLeaveAfterStay(t *testing.T) {
	s := newScene(t)
	s.Hold(true)
	s.closes(false, 1)
	s.Answer(false)
	s.closes(false, 2)
	s.Answer(true)
	s.closes(true, 2)
}

// The sheet is verified, or left, while the question is open.
func TestReleasedWhileAsking(t *testing.T) {
	s := newScene(t)
	s.Hold(true)
	s.closes(false, 1)
	s.Hold(false)
	s.closes(true, 1)
}

// Hold is a state, not a counter: the web page already adds up its holds.
func TestHoldIsNotCounted(t *testing.T) {
	s := newScene(t)
	s.Hold(true)
	s.Hold(true)
	s.Hold(false)
	s.closes(true, 0)
}

func TestHeldAgainAfterLeaving(t *testing.T) {
	s := newScene(t)
	s.Hold(true)
	s.closes(false, 1)
	s.Answer(true)
	s.Hold(true)
	s.closes(false, 2)
}

// within fails if fn does not end: a deadlock.
func within(t *testing.T, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("deadlock")
	}
}

// ask runs without the lock: it may use the guard itself.
func TestAskMayUseTheGuard(t *testing.T) {
	for name, c := range map[string]struct {
		ask   func(g *closeguard.Guard)
		after bool // MayClose once ask has returned
	}{
		"leave":     {func(g *closeguard.Guard) { g.Answer(true) }, true},
		"stay":      {func(g *closeguard.Guard) { g.Answer(false) }, false},
		"release":   {func(g *closeguard.Guard) { g.Hold(false) }, true},
		"hold":      {func(g *closeguard.Guard) { g.Hold(true) }, false},
		"may close": {func(g *closeguard.Guard) { g.MayClose() }, false},
	} {
		t.Run(name, func(t *testing.T) {
			var g *closeguard.Guard
			g = closeguard.New(func() { c.ask(g) })
			g.Hold(true)
			within(t, func() {
				if g.MayClose() {
					t.Error("MayClose() = true while held")
				}
				if got := g.MayClose(); got != c.after {
					t.Errorf("MayClose() after ask = %v, want %v", got, c.after)
				}
			})
		})
	}
}

func TestConcurrentClosesAskOnce(t *testing.T) {
	s := newScene(t)
	s.Hold(true)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			<-start
			if s.MayClose() {
				t.Error("MayClose() = true while held")
			}
		})
	}
	close(start)
	wg.Wait()
	if n := s.asked.Load(); n != 1 {
		t.Errorf("questions = %d, want 1", n)
	}
}

// For the race detector: every method at the same time.
func TestConcurrentUse(t *testing.T) {
	s := newScene(t)
	within(t, func() {
		var wg sync.WaitGroup
		for i := range 8 {
			wg.Go(func() {
				for j := range 200 {
					switch (i + j) % 4 {
					case 0:
						s.Hold(j%2 == 0)
					case 1:
						s.Answer(j%3 == 0)
					default:
						s.MayClose()
					}
				}
			})
		}
		wg.Wait()
	})
	s.Hold(false)
	if !s.MayClose() {
		t.Error("MayClose() = false after the release")
	}
}
