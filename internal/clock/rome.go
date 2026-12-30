package clock

import (
	"time"
	_ "time/tzdata" // Europe/Rome also where the system has no zoneinfo (distroless)
)

var rome = mustLoad("Europe/Rome")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic("clock: time zone " + name + ": " + err.Error())
	}
	return loc
}

// InRome is an instant in Europe/Rome, the time zone of every school.
func InRome(t time.Time) time.Time { return t.In(rome) }

// RomeMidnight is the start of a day (YYYY-MM-DD) in Europe/Rome.
func RomeMidnight(day string) (time.Time, error) {
	return time.ParseInLocation(time.DateOnly, day, rome)
}

// RomeDate is the date (YYYY-MM-DD) of an instant in Europe/Rome.
func RomeDate(t time.Time) string { return InRome(t).Format("2006-01-02") }
