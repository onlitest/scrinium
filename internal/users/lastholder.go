package users

import (
	"context"
	"fmt"
	"net/http"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// ErrLastKeyHolder refuses a revocation or a reactivation that would delete the last usable
// copy of a key (docs/specs/fetta-3.md §4.2, §4.4).
var ErrLastKeyHolder = httpapi.NewError(http.StatusConflict, "last_key_holder",
	"No other principal holds one of the keys: deliver the keys to another principal first.")

// checkLastHolder returns ErrLastKeyHolder when the user holds the registry key,
// the key of an open year or a grant on an active or suspended initiative that
// no other active or locked principal holds. Teachers do not count: they
// cannot hand keys to anyone. Call it in the transaction that deletes them.
func checkLastHolder(ctx context.Context, q *sqlcdb.Queries, userID string) error {
	registry, err := q.CountSoleRegistryKey(ctx, userID)
	if err != nil {
		return fmt.Errorf("users: sole registry key: %w", err)
	}
	years, err := q.CountSoleYearKeys(ctx, userID)
	if err != nil {
		return fmt.Errorf("users: sole year keys: %w", err)
	}
	grants, err := q.ListSoleGrants(ctx, userID)
	if err != nil {
		return fmt.Errorf("users: sole grants: %w", err)
	}
	if registry > 0 || years > 0 || len(grants) > 0 {
		return ErrLastKeyHolder
	}
	return nil
}
