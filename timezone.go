package calendarlinks

import (
	"fmt"
	"strings"
	"time"
)

type onset struct {
	at       time.Time
	from, to int
	daylight bool
	name     string
}

// zoneOnsets includes the state at the window opening and each actual change.
func zoneOnsets(zone *time.Location, start, end time.Time) []onset {
	cursor := start.In(zone)
	name, offset := cursor.Zone()
	onsets := []onset{{at: cursor, from: offset, to: offset, daylight: cursor.IsDST(), name: name}}
	for cursor.Before(end) {
		_, next := cursor.ZoneBounds()
		if next.IsZero() || !next.Before(end) {
			break
		}
		if !next.After(cursor) {
			// Go's POSIX tail can end its synthetic interval at the last day
			// of a leap year. Move to the next year to read its next interval.
			cursor = time.Date(cursor.UTC().Year()+1, 1, 1, 0, 0, 0, 0, time.UTC).In(zone)
			continue
		}
		cursor = next.In(zone)
		name, nextOffset := cursor.Zone()
		last := onsets[len(onsets)-1]
		if nextOffset != offset || name != last.name || cursor.IsDST() != last.daylight {
			onsets = append(onsets, onset{at: cursor, from: offset, to: nextOffset, daylight: cursor.IsDST(), name: name})
		}
		offset = nextOffset
	}
	return onsets
}

func repeatedInstant(date time.Time) bool {
	onsets := zoneOnsets(date.Location(), date.Add(-48*time.Hour), date.Add(time.Second))
	for _, onset := range onsets[1:] {
		if onset.from > onset.to && date.Before(onset.at.Add(time.Duration(onset.from-onset.to)*time.Second)) {
			return true
		}
	}
	return false
}

func timezoneComponent(zone *time.Location, l *Link) []string {
	start := l.from.AddDate(-1, 0, 0)
	end := l.to.AddDate(1, 0, 0)
	onsets := zoneOnsets(zone, start, end.Add(6*366*24*time.Hour))
	lines := []string{"BEGIN:VTIMEZONE", "TZID:" + zone.String()}
	for i, onset := range onsets {
		if !onset.at.Before(end) {
			break
		}
		kind := "STANDARD"
		if onset.daylight {
			kind = "DAYLIGHT"
		}
		local := onset.at.UTC().Add(time.Duration(onset.from) * time.Second)
		lines = append(lines, "BEGIN:"+kind, "DTSTART:"+local.Format(localFormat), "TZOFFSETFROM:"+formatOffset(onset.from), "TZOFFSETTO:"+formatOffset(onset.to))
		if i > 0 {
			last := true
			var candidates []time.Time
			for j := i; j < len(onsets); j++ {
				next := onsets[j]
				if next.daylight == onset.daylight {
					candidates = append(candidates, next.at.UTC().Add(time.Duration(next.from)*time.Second))
					if j > i && next.at.Before(end) {
						last = false
					}
				}
			}
			if last {
				if rule := annualRule(candidates); rule != "" {
					lines = append(lines, rule)
				}
			}
		}
		lines = append(lines, "TZNAME:"+EscapeText(onset.name), "END:"+kind)
	}
	return append(lines, "END:VTIMEZONE")
}

func annualRule(onsets []time.Time) string {
	if len(onsets) < 3 {
		return ""
	}
	first := onsets[0]
	week := (first.Day()-1)/7 + 1
	alwaysLast, sameWeek := true, true
	for _, local := range onsets {
		if local.Month() != first.Month() || local.Weekday() != first.Weekday() || local.Format("150405") != first.Format("150405") {
			return ""
		}
		alwaysLast = alwaysLast && local.AddDate(0, 0, 7).Month() != local.Month()
		sameWeek = sameWeek && (local.Day()-1)/7+1 == week
	}
	if alwaysLast {
		week = -1
	} else if !sameWeek {
		return ""
	}
	return fmt.Sprintf("RRULE:FREQ=YEARLY;BYMONTH=%d;BYDAY=%d%s", first.Month(), week, strings.ToUpper(first.Weekday().String()[:2]))
}

func formatOffset(offset int) string {
	sign := "+"
	if offset < 0 {
		sign = "-"
		offset = -offset
	}
	value := fmt.Sprintf("%s%02d%02d", sign, offset/3600, offset%3600/60)
	if offset%60 != 0 {
		value += fmt.Sprintf("%02d", offset%60)
	}
	return value
}
