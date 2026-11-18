package importer

// Schedules (design section 6a): Dokploy keeps a time zone per schedule;
// Stackstead reads schedules in UTC. A schedule at a fixed time is shifted
// by the zone's offset today, moving the day when it crosses midnight; one
// that cannot be shifted exactly is kept as it is with a note to check it.

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ConvertSchedule turns a five-field cron in tz into UTC. note says what to
// check: the run moving with daylight saving, or a schedule kept as written.
func ConvertSchedule(cron, tz string) (utc string, note string, err error) {
	f := strings.Fields(cron)
	if len(f) != 5 {
		return "", "", fmt.Errorf("%q is not a five-field schedule", cron)
	}
	if tz == "" || tz == "UTC" || tz == "Etc/UTC" {
		return cron, "", nil
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return "", "", fmt.Errorf("%q is not a time zone Stackstead knows", tz)
	}
	now := time.Now().In(loc)
	_, offset := now.Zone()
	if hasDST(loc, now.Year()) {
		note = "Its time zone, " + tz + ", has daylight saving: in UTC the run moves by an hour for part of the year."
	}
	minute, errM := strconv.Atoi(f[0])
	hour, errH := strconv.Atoi(f[1])
	if errM != nil || errH != nil {
		if offset%3600 == 0 && f[1] == "*" {
			return cron, note, nil // every hour: the same in UTC
		}
		return cron, strings.TrimSpace(note + " It is kept as written, in " + tz + " time: check it by hand."), nil
	}
	total := hour*60 + minute - offset/60
	shift := 0
	switch {
	case total < 0:
		total += 1440
		shift = -1
	case total >= 1440:
		total -= 1440
		shift = 1
	}
	f[0], f[1] = strconv.Itoa(total%60), strconv.Itoa(total/60)
	if shift != 0 {
		if f[2] != "*" {
			return cron, strings.TrimSpace(note + " It crosses midnight in UTC on a day of the month: kept as written, check it by hand."), nil
		}
		if f[4] != "*" {
			days, ok := shiftWeekdays(f[4], shift)
			if !ok {
				return cron, strings.TrimSpace(note + " It crosses midnight in UTC: kept as written, check it by hand."), nil
			}
			f[4] = days
		}
	}
	return strings.Join(f, " "), note, nil
}

// shiftWeekdays moves a list of weekday numbers by shift days.
func shiftWeekdays(field string, shift int) (string, bool) {
	var out []string
	for _, part := range strings.Split(field, ",") {
		d, err := strconv.Atoi(part)
		if err != nil || d < 0 || d > 7 {
			return "", false
		}
		out = append(out, strconv.Itoa(((d%7)+shift+7)%7))
	}
	return strings.Join(out, ","), true
}

// hasDST reports whether loc's offset changes during year.
func hasDST(loc *time.Location, year int) bool {
	_, jan := time.Date(year, 1, 1, 12, 0, 0, 0, loc).Zone()
	_, jul := time.Date(year, 7, 1, 12, 0, 0, 0, loc).Zone()
	return jan != jul
}
