package model

import "time"

// Belarusian non-working holidays with a fixed date, as month and day.
var belarusHolidays = map[string]bool{
	"01-01": true, "01-02": true, "01-07": true, "03-08": true, "05-01": true,
	"05-09": true, "07-03": true, "11-07": true, "12-25": true,
}

// belarusMovedDays lists the working days the Council of Ministers moves, by
// year: false is an extra day off, true a working Saturday. Add each year when
// its resolution is published (2027: resolution No. 499 of 3 October 2026).
var belarusMovedDays = map[int]map[string]bool{
	2027: {"05-10": false, "05-08": true},
}

// radunitsa is the Tuesday nine days after Orthodox Easter. The calculation
// holds from 1900 to 2099.
func radunitsa(year int) time.Time {
	d := (19*(year%19) + 15) % 30
	e := (2*(year%4) + 4*(year%7) - d + 34) % 7
	// Easter in the Julian calendar, which is 13 days behind.
	easter := time.Date(year, time.Month((d+e+114)/31), (d+e+114)%31+1, 0, 0, 0, 0, InvoiceLocation).AddDate(0, 0, 13)
	return easter.AddDate(0, 0, 9)
}

func isBelarusBusinessDay(day time.Time) bool {
	key := day.Format("01-02")
	if working, moved := belarusMovedDays[day.Year()][key]; moved {
		return working
	}
	if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday || belarusHolidays[key] {
		return false
	}
	return day.Format(time.DateOnly) != radunitsa(day.Year()).Format(time.DateOnly)
}

// ActsDueAt is when the acts for the month starting at month are created: 09:00
// Minsk time on the third business day of the following month.
func ActsDueAt(month time.Time) time.Time {
	year, number, _ := month.Date()
	day := time.Date(year, number+1, 1, 9, 0, 0, 0, InvoiceLocation)
	for count := 0; ; day = day.AddDate(0, 0, 1) {
		if isBelarusBusinessDay(day) {
			if count++; count == 3 {
				return day
			}
		}
	}
}
