package grants

import (
	"testing"

	"github.com/onlitest/scrinium/internal/identity"
)

func TestStateAndValidity(t *testing.T) {
	const starts, ends = "2026-11-01", "2027-01-31"
	for _, c := range []struct {
		today, state string
	}{
		{"2026-10-31", StateScheduled},
		{starts, StateActive},
		{"2026-12-15", StateActive},
		{ends, StateActive},
		{"2027-02-01", StateEnded},
	} {
		if got := state(starts, ends, c.today); got != c.state {
			t.Errorf("state on %s = %s, want %s", c.today, got, c.state)
		}
		if got := valid(identity.RoleTeacher, starts, ends, c.today); got != (c.state == StateActive) {
			t.Errorf("teacher grant valid on %s = %v", c.today, got)
		}
		if !valid(identity.RolePrincipal, starts, ends, c.today) {
			t.Errorf("principal grant not valid on %s", c.today)
		}
	}
	// A scheduled grant cut by an earlier expiry is ended on every day.
	for _, today := range []string{"2027-01-04", "2027-01-05", "2027-01-07", "2027-01-10", "2027-01-11"} {
		if got := state("2027-01-10", "2027-01-05", today); got != StateEnded {
			t.Errorf("grant ending before its start: state on %s = %s, want ended", today, got)
		}
	}
}
