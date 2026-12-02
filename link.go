// Package calendarlinks generates add-to-calendar URLs and RFC 5545 files.
package calendarlinks

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

var (
	ErrNegativeDateRange = errors.New("the event must not end before it starts")
	ErrInvalidDayCount   = errors.New("an all-day event must last at least one day")
	ErrInvalidGuestEmail = errors.New("invalid guest email")
	ErrInvalidOption     = errors.New("invalid generator option")
)

// Generator renders an event. Implement it to add another calendar service.
type Generator interface {
	Generate(*Link) (string, error)
}

// GeneratorFunc adapts a function to a Generator.
type GeneratorFunc func(*Link) (string, error)

func (f GeneratorFunc) Generate(link *Link) (string, error) { return f(link) }

// Guest is a plain email address with a required or optional attendance role.
type Guest struct {
	Email    string
	Optional bool
}

// Link is an event. Its end is exclusive and normalized into the start timezone.
// Configure a Link before sharing it. Concurrent rendering is safe provided no
// caller mutates the link, its generators, or data used by generator hooks.
type Link struct {
	title       string
	from, to    time.Time
	toTimezone  *time.Location
	allDay      bool
	guests      []Guest
	Description string
	Address     string
}

// New creates a timed event, preserving the original endpoint timezones.
// Equal start and end instants are allowed.
func New(title string, from, to time.Time) (*Link, error) {
	if from.After(to) {
		return nil, ErrNegativeDateRange
	}
	return &Link{title: title, from: from, to: to.In(from.Location()), toTimezone: to.Location()}, nil
}

// NewAllDay creates an event lasting days calendar days, not multiples of 24 hours.
func NewAllDay(title string, from time.Time, days int) (*Link, error) {
	if days < 1 {
		return nil, ErrInvalidDayCount
	}
	link, err := New(title, from, from.AddDate(0, 0, days))
	if err != nil {
		return nil, err
	}
	link.allDay = true
	return link, nil
}

// NewAllDayRange uses inclusive calendar dates. Clock times are discarded and
// the end date is read in the start timezone without converting its instant.
func NewAllDayRange(title string, from, through time.Time) (*Link, error) {
	start := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())
	end := time.Date(through.Year(), through.Month(), through.Day(), 0, 0, 0, 0, from.Location())
	if end.Before(start) {
		return nil, ErrNegativeDateRange
	}
	link, err := New(title, start, end.AddDate(0, 0, 1))
	if err != nil {
		return nil, err
	}
	link.allDay = true
	link.toTimezone = through.Location()
	return link, nil
}

func (l *Link) Title() string                { return l.title }
func (l *Link) From() time.Time              { return l.from }
func (l *Link) To() time.Time                { return l.to }
func (l *Link) FromTimezone() *time.Location { return l.from.Location() }
func (l *Link) ToTimezone() *time.Location   { return l.toTimezone }
func (l *Link) IsAllDay() bool               { return l.allDay }

// Guests returns a copy of the guest list in insertion order.
func (l *Link) Guests() []Guest { return append([]Guest(nil), l.guests...) }

// AddGuest adds an attendee. Duplicate addresses keep their first spelling and role.
func (l *Link) AddGuest(email string, optional bool) error {
	return l.AddGuests([]string{email}, optional)
}

// AddGuests validates the entire batch before adding any guests.
func (l *Link) AddGuests(emails []string, optional bool) error {
	for _, email := range emails {
		if !validEmail(email) {
			return fmt.Errorf("%w: %q", ErrInvalidGuestEmail, email)
		}
	}
	for _, email := range emails {
		found := false
		for _, guest := range l.guests {
			if strings.EqualFold(email, guest.Email) {
				found = true
				break
			}
		}
		if !found {
			l.guests = append(l.guests, Guest{Email: email, Optional: optional})
		}
	}
	return nil
}

func validEmail(email string) bool {
	local, domain, ok := strings.Cut(email, "@")
	if !ok || len(email) > 254 || len(local) == 0 || len(local) > 64 ||
		strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") || strings.Contains(local, "..") {
		return false
	}
	for _, c := range local {
		if !asciiAlphanumeric(c) && !strings.ContainsRune(".!#$%&'*+-/=?^_`{|}~", c) {
			return false
		}
	}
	if strings.HasPrefix(domain, "[") && strings.HasSuffix(domain, "]") {
		address := domain[1 : len(domain)-1]
		if len(address) >= 5 && strings.EqualFold(address[:5], "IPv6:") {
			ip := net.ParseIP(address[5:])
			return ip != nil && strings.Contains(address[5:], ":")
		}
		ip := net.ParseIP(address)
		return ip != nil && ip.To4() != nil && !strings.Contains(address, ":")
	}
	labels := strings.Split(domain, ".")
	if len(labels) < 2 || labels[len(labels)-1] == "" {
		return false
	}
	first := rune(labels[len(labels)-1][0])
	if !asciiAlphanumeric(first) || first >= '0' && first <= '9' {
		return false
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !asciiAlphanumeric(c) && c != '-' {
				return false
			}
		}
	}
	return true
}

func asciiAlphanumeric(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// HasDistinctTimezones reports whether generators should name both endpoint zones.
// Equal offsets collapse only when at least one zone does not name a place.
func (l *Link) HasDistinctTimezones() bool {
	if l.allDay || l.FromTimezone().String() == l.toTimezone.String() {
		return false
	}
	_, startOffset := l.from.Zone()
	_, endOffset := l.to.In(l.toTimezone).Zone()
	return startOffset != endOffset || namesPlace(l.FromTimezone()) && namesPlace(l.toTimezone)
}

// HasResolvableTimezones reports whether services can resolve every emitted zone.
// Use time.LoadLocation for IANA zones and time.UTC for UTC. Unnamed offsets,
// Local, abbreviations and the Etc/ family fall back to UTC instants.
func (l *Link) HasResolvableTimezones() bool {
	return resolvable(l.FromTimezone()) && (!l.HasDistinctTimezones() || resolvable(l.toTimezone))
}

func namesPlace(zone *time.Location) bool {
	name := zone.String()
	if strings.HasPrefix(name, "Etc/") {
		return false
	}
	switch name {
	case "UTC", "Zulu", "Universal", "Greenwich", "GMT0", "GMT", "UCT", "CET", "EST", "MST", "HST", "MET", "WET", "EET", "Local", "":
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}

func resolvable(zone *time.Location) bool {
	name := zone.String()
	switch name {
	case "UTC":
		return true
	case "CST6CDT", "EST5EDT", "Factory", "GMT+0", "GMT-0", "MST7MDT", "PST8PDT":
		return false
	}
	return namesPlace(zone)
}

// FormatWith renders with a built-in or custom generator.
func (l *Link) FormatWith(generator Generator) (string, error) { return generator.Generate(l) }

func (l *Link) Google(parameters ...Parameter) string {
	return (WebGenerator{Service: Google, Parameters: parameters}).generate(l)
}
func (l *Link) Yahoo(parameters ...Parameter) string {
	return (WebGenerator{Service: Yahoo, Parameters: parameters}).generate(l)
}
func (l *Link) WebOutlook(parameters ...Parameter) string {
	return (WebGenerator{Service: WebOutlook, Parameters: parameters}).generate(l)
}
func (l *Link) WebOffice(parameters ...Parameter) string {
	return (WebGenerator{Service: WebOffice, Parameters: parameters}).generate(l)
}

// ICS returns a base64 data URI using the default ICS options.
func (l *Link) ICS() (string, error) { return (ICS{}).Generate(l) }

// ICSWithTimezones retains named zones except for repeated local instants.
func (l *Link) ICSWithTimezones() (string, error) {
	return (ICS{WithTimezones: true}).Generate(l)
}
