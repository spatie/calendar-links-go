package calendarlinks_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	calendarlinks "github.com/spatie/calendar-links-go"
)

// PHP-generated expected bytes and captured TZDB files are shared with the Rust
// port. Loading the captured files avoids host TZDB differences in snapshots.
func TestPHPOutput(t *testing.T) {
	data, err := os.ReadFile("testdata/php.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Title, From, To, Description, Address string
		Days                                        int
		Guests                                      [][2]json.RawMessage
		Parameters                                  [][2]*string
		Options                                     struct {
			UID, URL, ProdID, RRule *string
			DTStamp                 *time.Time
			Reminder                json.RawMessage
			Transparency            string `json:"TRANSP"`
			Class                   string
			MicrosoftBusyStatus     string `json:"X-MICROSOFT-CDO-BUSYSTATUS"`
		}
		Expected map[string]string
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			from := fixtureTime(t, c.From)
			var link *calendarlinks.Link
			var err error
			if c.Days > 0 {
				link, err = calendarlinks.NewAllDay(c.Title, from, c.Days)
			} else {
				link, err = calendarlinks.New(c.Title, from, fixtureTime(t, c.To))
			}
			if err != nil {
				t.Fatal(err)
			}
			link.Description, link.Address = c.Description, c.Address
			for _, guest := range c.Guests {
				var email string
				var optional bool
				if err := json.Unmarshal(guest[0], &email); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(guest[1], &optional); err != nil {
					t.Fatal(err)
				}
				if err := link.AddGuest(email, optional); err != nil {
					t.Fatal(err)
				}
			}
			var parameters []calendarlinks.Parameter
			for _, parameter := range c.Parameters {
				value := ""
				if parameter[1] != nil {
					value = *parameter[1]
				}
				parameters = append(parameters, calendarlinks.Parameter{Key: *parameter[0], Value: value})
			}
			var reminder *calendarlinks.Reminder
			if len(c.Options.Reminder) > 0 {
				reminder = &calendarlinks.Reminder{}
				if string(c.Options.Reminder) != "[]" {
					if err := json.Unmarshal(c.Options.Reminder, reminder); err != nil {
						t.Fatal(err)
					}
				}
			}
			options := calendarlinks.ICSOptions{
				UID: c.Options.UID, URL: c.Options.URL, ProdID: c.Options.ProdID,
				RRule: c.Options.RRule, DTStamp: c.Options.DTStamp, Reminder: reminder,
				Transparency: c.Options.Transparency, Class: c.Options.Class,
				MicrosoftBusyStatus: c.Options.MicrosoftBusyStatus,
			}
			generators := map[string]calendarlinks.Generator{
				"google":             calendarlinks.WebGenerator{Service: calendarlinks.Google, Parameters: parameters},
				"yahoo":              calendarlinks.WebGenerator{Service: calendarlinks.Yahoo, Parameters: parameters},
				"web_outlook":        calendarlinks.WebGenerator{Service: calendarlinks.WebOutlook, Parameters: parameters},
				"web_office":         calendarlinks.WebGenerator{Service: calendarlinks.WebOffice, Parameters: parameters},
				"ics":                calendarlinks.ICS{Options: options, Format: calendarlinks.FormatFile},
				"ics_uri":            calendarlinks.ICS{Options: options},
				"ics_with_timezones": calendarlinks.ICS{Options: options, Format: calendarlinks.FormatFile, WithTimezones: true},
			}
			for name, generator := range generators {
				t.Run(name, func(t *testing.T) {
					got, err := link.FormatWith(generator)
					if err != nil {
						t.Fatal(err)
					}
					if got != c.Expected[name] {
						t.Fatalf("output differs from PHP\ngot:  %q\nwant: %q", got, c.Expected[name])
					}
				})
			}
		})
	}
}

func fixtureTime(t *testing.T, value string) time.Time {
	t.Helper()
	zone := time.UTC
	index := strings.IndexByte(value, '[')
	if index >= 0 {
		name := value[index+1 : len(value)-1]
		data, err := os.ReadFile(filepath.Join("testdata", "zoneinfo", name))
		if err != nil {
			t.Fatal(err)
		}
		zone, err = time.LoadLocationFromTZData(name, data)
		if err != nil {
			t.Fatal(err)
		}
		value = value[:index]
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04Z07:00", "2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if date, err := time.ParseInLocation(layout, value, zone); err == nil {
			if index >= 0 {
				return date.In(zone)
			}
			return date
		}
	}
	t.Fatalf("invalid fixture datetime %q", value)
	return time.Time{}
}
