package calendarlinks_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	calendarlinks "github.com/spatie/calendar-links-go"
)

func TestDateRanges(t *testing.T) {
	from := fixtureTime(t, "2026-03-28T10:00[Europe/Brussels]")
	if _, err := calendarlinks.New("Reversed", from, from.Add(-time.Second)); !errors.Is(err, calendarlinks.ErrNegativeDateRange) {
		t.Fatal(err)
	}
	if _, err := calendarlinks.New("Instant", from, from); err != nil {
		t.Fatal(err)
	}
	for _, days := range []int{0, -1} {
		if _, err := calendarlinks.NewAllDay("Invalid", from, days); !errors.Is(err, calendarlinks.ErrInvalidDayCount) {
			t.Fatal(err)
		}
	}
	link, err := calendarlinks.NewAllDay("DST", from, 2)
	if err != nil {
		t.Fatal(err)
	}
	if link.To().Format(time.RFC3339) != "2026-03-30T10:00:00+02:00" || link.To().Sub(link.From()) != 47*time.Hour {
		t.Fatal(link.To())
	}
	long, err := calendarlinks.NewAllDay("Long event", from, 120000)
	if err != nil {
		t.Fatal(err)
	}
	body, err := (calendarlinks.ICS{Format: calendarlinks.FormatFile}).Generate(long)
	if err != nil || !strings.Contains(body, "DURATION:P120000D\r\n") {
		t.Fatal(body, err)
	}
	link, err = calendarlinks.NewAllDayRange("Dates", fixtureTime(t, "2026-01-01T23:30[America/Los_Angeles]"), fixtureTime(t, "2026-01-03T01:00[Asia/Tokyo]"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(link.Google(), "dates=20260101/20260104") || link.HasDistinctTimezones() {
		t.Fatal(link.Google())
	}
	if _, err := calendarlinks.NewAllDayRange("Reversed", from, from.AddDate(0, 0, -1)); !errors.Is(err, calendarlinks.ErrNegativeDateRange) {
		t.Fatal(err)
	}
	flight, err := calendarlinks.New("Flight", fixtureTime(t, "2027-03-15T09:00[Asia/Tokyo]"), fixtureTime(t, "2027-03-15T09:30[America/Los_Angeles]"))
	if err != nil {
		t.Fatal(err)
	}
	if flight.To().Format(time.RFC3339) != "2027-03-16T01:30:00+09:00" || flight.ToTimezone().String() != "America/Los_Angeles" {
		t.Fatal(flight.To())
	}
}

func TestGuests(t *testing.T) {
	link, _ := calendarlinks.New("Guests", time.Time{}, time.Time{})
	for _, email := range []string{"not-an-email", "Name <a@example.com>", `"a,b"@example.com`, "a\r\n@example.com", "é@example.com", "a@localhost", ".a@example.com", "a..b@example.com", "a@-example.com", "a@x.123", "a@[999.1.1.1]"} {
		if err := link.AddGuest(email, false); !errors.Is(err, calendarlinks.ErrInvalidGuestEmail) {
			t.Fatalf("%q: %v", email, err)
		}
	}
	for _, email := range []string{"Freek@example.com", "a+b@example.com", "who?what&why=how/now%then@example.com", "ip@[127.0.0.1]", "ip@[IPv6:2001:db8::1]"} {
		if err := link.AddGuest(email, false); err != nil {
			t.Fatal(err)
		}
	}
	if err := link.AddGuest("FREEK@example.com", true); err != nil {
		t.Fatal(err)
	}
	before := link.Guests()
	if len(before) != 5 || before[0].Optional || before[0].Email != "Freek@example.com" {
		t.Fatal(before)
	}
	if err := link.AddGuests([]string{"new@example.com", "broken"}, false); !errors.Is(err, calendarlinks.ErrInvalidGuestEmail) {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, link.Guests()) {
		t.Fatal("invalid batch changed the guest list")
	}
	before[0].Email = "changed@example.com"
	if link.Guests()[0].Email != "Freek@example.com" {
		t.Fatal("guest slice leaked")
	}
}

func TestCustomGenerators(t *testing.T) {
	link, _ := calendarlinks.New("Work, play", time.Date(2027, 3, 15, 9, 0, 0, 0, time.UTC), time.Date(2027, 3, 15, 10, 0, 0, 0, time.UTC))
	for _, service := range []calendarlinks.Service{calendarlinks.Google, calendarlinks.Yahoo, calendarlinks.WebOutlook, calendarlinks.WebOffice} {
		url, err := link.FormatWith(calendarlinks.WebGenerator{Service: service, BaseURL: "https://example.com/?v=1", Parameters: []calendarlinks.Parameter{{Key: "test", Value: "a b"}}, EncodeValue: func(s string) string { return calendarlinks.Encode(strings.ToUpper(s), false) }})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(url, "https://example.com/?v=1&") || !strings.Contains(url, "WORK%2C%20PLAY") || !strings.HasSuffix(url, "&test=A%20B") {
			t.Fatal(url)
		}
	}
	generator := calendarlinks.ICS{
		Format:  calendarlinks.FormatFile,
		Options: calendarlinks.ICSOptions{Reminder: &calendarlinks.Reminder{}},
		CalendarProperties: func(l *calendarlinks.Link) []string {
			return []string{"X-WR-CALNAME:" + calendarlinks.EscapeText(l.Title())}
		},
		EventProperties: func(l *calendarlinks.Link) []string {
			return []string{"CATEGORIES:" + calendarlinks.EscapeText(l.Title()), "STATUS:CONFIRMED"}
		},
	}
	body, err := link.FormatWith(generator)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, `CATEGORIES:Work\, play`) || strings.Index(body, "X-WR-CALNAME") > strings.Index(body, "BEGIN:VEVENT") || strings.Index(body, "STATUS:CONFIRMED") > strings.Index(body, "BEGIN:VALARM") {
		t.Fatal(body)
	}
	got, err := link.FormatWith(calendarlinks.GeneratorFunc(func(l *calendarlinks.Link) (string, error) { return "event:" + l.Title(), nil }))
	if err != nil || got != "event:Work, play" {
		t.Fatal(got, err)
	}
	sentinel := errors.New("generator failure")
	_, err = link.FormatWith(calendarlinks.GeneratorFunc(func(*calendarlinks.Link) (string, error) { return "", sentinel }))
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
}

func TestInvalidOptions(t *testing.T) {
	link, _ := calendarlinks.New("Options", time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC))
	for _, generator := range []calendarlinks.Generator{
		calendarlinks.ICS{Format: calendarlinks.Format(99)},
		calendarlinks.WebGenerator{Service: calendarlinks.Service(99)},
		calendarlinks.ICS{Options: calendarlinks.ICSOptions{Transparency: "maybe"}},
		calendarlinks.ICS{Options: calendarlinks.ICSOptions{Class: "x-private"}},
		calendarlinks.ICS{Options: calendarlinks.ICSOptions{Class: "publıc"}},
		calendarlinks.ICS{Options: calendarlinks.ICSOptions{MicrosoftBusyStatus: "working"}},
	} {
		if _, err := link.FormatWith(generator); !errors.Is(err, calendarlinks.ErrInvalidOption) {
			t.Fatal(err)
		}
	}
	for _, control := range []string{"\r", "\n", "\t", "\x00", "\x7f", strings.Repeat("\x80", 200)} {
		value := "https://example.com/" + control + "ATTENDEE:attacker@example.com"
		for _, options := range []calendarlinks.ICSOptions{{URL: &value}, {RRule: &value}} {
			if _, err := (calendarlinks.ICS{Options: options}).Generate(link); !errors.Is(err, calendarlinks.ErrInvalidOption) {
				t.Fatal(err)
			}
		}
	}
}

func TestFoldingAndConcurrentRendering(t *testing.T) {
	link, _ := calendarlinks.New(strings.Repeat("é😉", 200)+"\r\nEND:VEVENT\x01", time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC))
	body, err := (calendarlinks.ICS{Format: calendarlinks.FormatFile}).Generate(link)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(body, "\r\n") {
		if len(line) > 75 || !utf8.ValidString(line) {
			t.Fatal("invalid folded line", line)
		}
	}
	unfolded := strings.ReplaceAll(body, "\r\n ", "")
	if !strings.Contains(unfolded, "SUMMARY:"+strings.Repeat("é😉", 200)+`\nEND:VEVENT`) || strings.Count(unfolded, "\r\nEND:VEVENT\r\n") != 1 || !strings.HasSuffix(body, "\r\n") {
		t.Fatal(body)
	}
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			got, err := (calendarlinks.ICS{Format: calendarlinks.FormatFile}).Generate(link)
			if err != nil || got != body {
				t.Error("concurrent output differs", err)
			}
		})
	}
	wg.Wait()
}

func TestFutureTimezoneRules(t *testing.T) {
	for _, c := range []struct {
		zone               string
		daylight, standard string
	}{
		{"Europe/Brussels", "20400325T020000", "20401028T030000"},
		{"America/Los_Angeles", "20400311T020000", "20401104T020000"},
	} {
		t.Run(c.zone, func(t *testing.T) {
			link, err := calendarlinks.New("Future", fixtureTime(t, "2041-01-15T09:00["+c.zone+"]"), fixtureTime(t, "2041-01-15T10:00["+c.zone+"]"))
			if err != nil {
				t.Fatal(err)
			}
			body, err := (calendarlinks.ICS{Format: calendarlinks.FormatFile, WithTimezones: true}).Generate(link)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(body, "DTSTART:"+c.daylight+"\r\n") || !strings.Contains(body, "DTSTART:"+c.standard+"\r\n") || strings.Count(body, "RRULE:FREQ=YEARLY;") != 2 {
				t.Fatal(body)
			}
		})
	}
}

func ExampleNew() {
	zone, err := time.LoadLocation("Europe/Brussels")
	if err != nil {
		panic(err)
	}
	link, err := calendarlinks.New("Birthday party",
		time.Date(2027, 3, 15, 10, 0, 0, 0, zone),
		time.Date(2027, 3, 15, 17, 0, 0, 0, zone))
	if err != nil {
		panic(err)
	}
	fmt.Println(link.Google())
	// Output: https://calendar.google.com/calendar/render?action=TEMPLATE&dates=20270315T100000/20270315T170000&ctz=Europe/Brussels&text=Birthday+party
}
