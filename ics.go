package calendarlinks

import (
	"crypto/md5"
	"encoding/base64"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Format controls ICS presentation. The zero value is a base64 data URI.
type Format uint8

const (
	FormatHTML Format = iota
	FormatFile
)

// Reminder is a display alarm. Nil fields mean "Reminder: <title>" and fifteen
// minutes before the event. Time, when supplied, is an absolute instant.
type Reminder struct {
	Description *string
	Time        *time.Time
}

// ICSOptions holds optional RFC 5545 properties. Pointer fields distinguish an
// absent property from an explicitly empty value. String tokens are checked
// when generating. Dates and reminders are checked by Go's type system.
type ICSOptions struct {
	UID                 *string
	URL                 *string
	ProdID              *string
	DTStamp             *time.Time
	Reminder            *Reminder
	Transparency        string
	Class               string
	RRule               *string
	MicrosoftBusyStatus string
}

// ICS renders RFC 5545 calendars. Its zero value returns a data URI.
// Property hooks return trusted, already escaped content lines, not components.
// CalendarProperties runs before VTIMEZONE, EventProperties before VALARM.
// Use EscapeText for TEXT values. Do not pass unchecked user input to hooks.
type ICS struct {
	Options            ICSOptions
	Format             Format
	WithTimezones      bool
	CalendarProperties func(*Link) []string
	EventProperties    func(*Link) []string
}

func (g ICS) Generate(l *Link) (string, error) {
	if g.Format > FormatFile {
		return "", fmt.Errorf("%w: ICS format %d", ErrInvalidOption, g.Format)
	}
	o := g.Options
	for _, property := range []struct {
		name  string
		value *string
	}{{"URL", o.URL}, {"RRULE", o.RRule}} {
		if property.value != nil && (!utf8.ValidString(*property.value) || strings.ContainsFunc(*property.value, func(c rune) bool { return c < 32 || c == 127 })) {
			return "", fmt.Errorf("%w: %s must be UTF-8 without control characters", ErrInvalidOption, property.name)
		}
	}
	var tokens []string
	for _, property := range []struct {
		name, value string
		allowed     []string
	}{
		{"TRANSP", o.Transparency, []string{"OPAQUE", "TRANSPARENT"}},
		{"CLASS", o.Class, []string{"PUBLIC", "PRIVATE", "CONFIDENTIAL"}},
		{"X-MICROSOFT-CDO-BUSYSTATUS", o.MicrosoftBusyStatus, []string{"FREE", "TENTATIVE", "BUSY", "OOF"}},
	} {
		if property.value == "" {
			continue
		}
		value := strings.ToUpper(property.value)
		valid := false
		for _, allowed := range property.allowed {
			valid = valid || value == allowed
		}
		if !valid || strings.ContainsFunc(property.value, func(c rune) bool { return c > 127 }) {
			return "", fmt.Errorf("%w: %s = %q", ErrInvalidOption, property.name, property.value)
		}
		tokens = append(tokens, property.name+":"+value)
	}
	prodID := "Spatie calendar-links"
	if o.ProdID != nil {
		prodID = *o.ProdID
	}
	lines := []string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:" + EscapeText(prodID)}
	if g.CalendarProperties != nil {
		lines = append(lines, g.CalendarProperties(l)...)
	}
	named := g.namesTimezones(l)
	endZone := l.FromTimezone()
	if l.HasDistinctTimezones() {
		endZone = l.toTimezone
	}
	if named {
		lines = append(lines, timezoneComponent(l.FromTimezone(), l)...)
		if l.FromTimezone().String() != endZone.String() {
			lines = append(lines, timezoneComponent(endZone, l)...)
		}
	}
	uid := fmt.Sprintf("%x", md5.Sum([]byte(l.from.Format("2006-01-02T15:04:05-07:00")+l.to.Format("2006-01-02T15:04:05-07:00")+l.title+l.Address)))
	if o.UID != nil {
		uid = *o.UID
	}
	stamp := l.from
	if o.DTStamp != nil {
		stamp = *o.DTStamp
	}
	lines = append(lines, "BEGIN:VEVENT", "UID:"+EscapeText(uid), "SUMMARY:"+EscapeText(l.title), "DTSTAMP:"+stamp.UTC().Format(utcFormat))
	switch {
	case l.allDay:
		start := time.Date(l.from.Year(), l.from.Month(), l.from.Day(), 0, 0, 0, 0, time.UTC)
		end := time.Date(l.to.Year(), l.to.Month(), l.to.Day(), 0, 0, 0, 0, time.UTC)
		days := max(int64(1), (end.Unix()-start.Unix())/86400)
		lines = append(lines, "DTSTART;VALUE=DATE:"+l.from.Format(dateFormat), fmt.Sprintf("DURATION:P%dD", days))
	case named:
		lines = append(lines, "DTSTART;TZID="+l.FromTimezone().String()+":"+l.from.Format(localFormat), "DTEND;TZID="+endZone.String()+":"+l.to.In(endZone).Format(localFormat))
	default:
		lines = append(lines, "DTSTART:"+l.from.UTC().Format(utcFormat), "DTEND:"+l.to.UTC().Format(utcFormat))
	}
	if o.RRule != nil {
		lines = append(lines, "RRULE:"+*o.RRule)
	}
	if l.Description != "" {
		lines = append(lines, "DESCRIPTION:"+EscapeText(stripTags(l.Description)))
	}
	if l.Address != "" {
		lines = append(lines, "LOCATION:"+EscapeText(l.Address))
	}
	for _, guest := range l.guests {
		role := "REQ-PARTICIPANT"
		if guest.Optional {
			role = "OPT-PARTICIPANT"
		}
		lines = append(lines, "ATTENDEE;ROLE="+role+":mailto:"+escapeCalendarAddress(guest.Email))
	}
	lines = append(lines, tokens...)
	if o.URL != nil {
		lines = append(lines, "URL;VALUE=URI:"+*o.URL)
	}
	if g.EventProperties != nil {
		lines = append(lines, g.EventProperties(l)...)
	}
	if reminder := o.Reminder; reminder != nil {
		description := "Reminder: " + l.title
		if reminder.Description != nil {
			description = *reminder.Description
		}
		trigger := "TRIGGER:-PT15M"
		if reminder.Time != nil {
			trigger = "TRIGGER;VALUE=DATE-TIME:" + reminder.Time.UTC().Format(utcFormat)
		}
		lines = append(lines, "BEGIN:VALARM", "ACTION:DISPLAY", "DESCRIPTION:"+EscapeText(description), trigger, "END:VALARM")
	}
	lines = append(lines, "END:VEVENT", "END:VCALENDAR")
	var body strings.Builder
	for _, line := range lines {
		budget := 75
		for len(line) > budget {
			end := budget
			for end > 0 && !utf8.RuneStart(line[end]) {
				end--
			}
			if end == 0 {
				return "", fmt.Errorf("%w: a content line is not valid UTF-8", ErrInvalidOption)
			}
			body.WriteString(line[:end])
			body.WriteString("\r\n ")
			line = line[end:]
			budget = 74
		}
		body.WriteString(line)
		body.WriteString("\r\n")
	}
	if g.Format == FormatFile {
		return body.String(), nil
	}
	return "data:text/calendar;charset=utf-8;base64," + base64.StdEncoding.EncodeToString([]byte(body.String())), nil
}

func (g ICS) namesTimezones(l *Link) bool {
	if l.allDay || !l.HasResolvableTimezones() {
		return false
	}
	if g.WithTimezones {
		end := l.to
		if l.HasDistinctTimezones() {
			end = end.In(l.toTimezone)
		}
		return !repeatedInstant(l.from) && !repeatedInstant(end)
	}
	if l.HasDistinctTimezones() {
		return true
	}
	if g.Options.RRule == nil {
		return false
	}
	start := l.from.AddDate(-1, 0, 0)
	end := l.to.AddDate(1, 0, 0).Add(6 * 366 * 24 * time.Hour)
	return len(zoneOnsets(l.FromTimezone(), start, end)) > 1
}

// EscapeText escapes an RFC 5545 TEXT value and drops forbidden controls.
func EscapeText(value string) string {
	escaped := strings.NewReplacer("\\", "\\\\", ";", "\\;", ",", "\\,", "\r\n", "\\n", "\r", "\\n", "\n", "\\n").Replace(value)
	return strings.Map(func(c rune) rune {
		if c < 32 && c != '\t' || c == 127 {
			return -1
		}
		return c
	}, escaped)
}

func escapeCalendarAddress(email string) string {
	return strings.NewReplacer("%", "%25", "&", "%26", "?", "%3F", "=", "%3D", "/", "%2F", "#", "%23").Replace(email)
}

// stripTags follows PHP strip_tags: markup is removed, text and entities remain.
func stripTags(input string) string {
	input = strings.ReplaceAll(input, "\x00", "")
	var b strings.Builder
	for i := 0; i < len(input); {
		if input[i] != '<' || i+1 < len(input) && strings.ContainsRune(" \t\r\n\v\f", rune(input[i+1])) {
			b.WriteByte(input[i])
			i++
			continue
		}
		i++
		start := i
		depth := 0
		var quote byte
		processing := i < len(input) && input[i] == '?'
		comment := strings.HasPrefix(input[i:], "!--")
		for i < len(input) {
			c := input[i]
			i++
			if comment {
				if c == '>' && i-start >= 3 && input[i-3:i] == "-->" {
					break
				}
			} else if quote != 0 {
				if c == quote && (!processing || i < 2 || input[i-2] != '\\') {
					quote = 0
				}
			} else if c == '\'' || c == '"' {
				quote = c
			} else if c == '<' && !(i < len(input) && strings.ContainsRune(" \t\r\n\v\f", rune(input[i]))) {
				depth++
			} else if c == '>' {
				if depth > 0 {
					depth--
				} else if !processing || i >= 2 && input[i-2] == '?' || strings.HasPrefix(input[start:], "?xml") {
					break
				}
			}
		}
	}
	return b.String()
}
