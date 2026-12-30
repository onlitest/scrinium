package httpapi

import (
	"database/sql"
	"time"
)

// timeFormat is the format of instants in API responses: RFC 3339 UTC with
// milliseconds.
const timeFormat = "2006-01-02T15:04:05.000Z"

// FormatTime renders a Unix millisecond instant for the API.
func FormatTime(ms int64) string { return time.UnixMilli(ms).UTC().Format(timeFormat) }

// OptTime is FormatTime for an optional instant: NULL gives null.
func OptTime(ms sql.NullInt64) *string {
	if !ms.Valid {
		return nil
	}
	v := FormatTime(ms.Int64)
	return &v
}
