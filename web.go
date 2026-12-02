package calendarlinks

import (
	"fmt"
	"strings"
)

// Service identifies a web calendar. Google is the zero value.
type Service uint8

const (
	Google Service = iota
	Yahoo
	WebOutlook
	WebOffice
)

// Parameter appends a query value. An empty Value writes a bare flag.
// Repeat a Key to send multiple values. "0" is not an empty value.
type Parameter struct{ Key, Value string }

// WebGenerator renders a web URL. BaseURL overrides the complete initial URL,
// including its initial query string. EncodeValue overrides value escaping.
type WebGenerator struct {
	Service     Service
	Parameters  []Parameter
	BaseURL     string
	EncodeValue func(string) string
}

func (g WebGenerator) Generate(link *Link) (string, error) {
	if g.Service > WebOffice {
		return "", fmt.Errorf("%w: service %d", ErrInvalidOption, g.Service)
	}
	return g.generate(link), nil
}

const (
	dateFormat  = "20060102"
	localFormat = "20060102T150405"
	utcFormat   = "20060102T150405Z"
)

func (g WebGenerator) generate(l *Link) string {
	base := g.BaseURL
	if base == "" {
		base = [...]string{
			"https://calendar.google.com/calendar/render?action=TEMPLATE",
			"https://calendar.yahoo.com/?v=60",
			"https://outlook.live.com/calendar/action/compose?path=/calendar/action/compose&rru=addevent",
			"https://outlook.cloud.microsoft/calendar/deeplink/compose?path=/calendar/action/compose&rru=addevent",
		}[g.Service]
	}
	var b strings.Builder
	b.WriteString(base)
	from, to := l.from, l.to
	switch g.Service {
	case Google:
		switch {
		case l.allDay:
			fmt.Fprintf(&b, "&dates=%s/%s", from.Format(dateFormat), to.Format(dateFormat))
			if l.HasResolvableTimezones() {
				fmt.Fprintf(&b, "&ctz=%s", l.FromTimezone())
			}
		case !l.HasResolvableTimezones():
			fmt.Fprintf(&b, "&dates=%s/%s", from.UTC().Format(utcFormat), to.UTC().Format(utcFormat))
		case l.HasDistinctTimezones():
			fmt.Fprintf(&b, "&dates=%s/%s&stz=%s&etz=%s", from.Format(localFormat), to.In(l.toTimezone).Format(localFormat), l.FromTimezone(), l.toTimezone)
		default:
			fmt.Fprintf(&b, "&dates=%s/%s&ctz=%s", from.Format(localFormat), to.Format(localFormat), l.FromTimezone())
		}
	case Yahoo:
		if l.allDay {
			fmt.Fprintf(&b, "&ST=%s", from.Format(dateFormat))
			if from.AddDate(0, 0, 1).Format(dateFormat) == to.Format(dateFormat) {
				b.WriteString("&DUR=allday")
			} else {
				fmt.Fprintf(&b, "&ET=%s", to.Format(dateFormat))
			}
		} else {
			fmt.Fprintf(&b, "&ST=%s&ET=%s", from.Format(localFormat), to.Format(localFormat))
		}
	default:
		if l.allDay {
			fmt.Fprintf(&b, "&startdt=%s&enddt=%s&allday=true", from.Format("2006-01-02"), to.Format("2006-01-02"))
		} else {
			fmt.Fprintf(&b, "&startdt=%s&enddt=%s", from.UTC().Format("2006-01-02T15:04:05Z"), to.UTC().Format("2006-01-02T15:04:05Z"))
		}
	}
	encode := g.EncodeValue
	if encode == nil {
		encode = func(s string) string { return Encode(s, g.Service == Google) }
	}
	keys := [3]string{"subject", "body", "location"}
	if g.Service == Google {
		keys = [3]string{"text", "details", "location"}
	} else if g.Service == Yahoo {
		keys = [3]string{"TITLE", "DESC", "in_loc"}
	}
	for i, value := range []string{l.title, l.Description, l.Address} {
		if i == 0 || value != "" {
			fmt.Fprintf(&b, "&%s=%s", keys[i], encode(value))
		}
	}
	var required, optional, all []string
	for _, guest := range l.guests {
		if g.Service == Google {
			address := guest.Email
			if guest.Optional {
				address += "_o"
			}
			all = append(all, address)
		} else {
			address := encode(guest.Email)
			all = append(all, address)
			if guest.Optional {
				optional = append(optional, address)
			} else {
				required = append(required, address)
			}
		}
	}
	if len(all) > 0 {
		switch g.Service {
		case Google:
			fmt.Fprintf(&b, "&add=%s", encode(strings.Join(all, ",")))
		case Yahoo:
			fmt.Fprintf(&b, "&inv_list=%s", strings.Join(all, ","))
		default:
			if len(required) > 0 {
				fmt.Fprintf(&b, "&to=%s", strings.Join(required, ","))
			}
			if len(optional) > 0 {
				fmt.Fprintf(&b, "&cc=%s", strings.Join(optional, ","))
			}
		}
	}
	for _, parameter := range g.Parameters {
		b.WriteByte('&')
		b.WriteString(Encode(parameter.Key, true))
		if parameter.Value == "" {
			continue
		}
		b.WriteByte('=')
		if g.Service == Yahoo && parameter.Key == "inv_list" {
			addresses := strings.Split(parameter.Value, ",")
			for i := range addresses {
				addresses[i] = encode(addresses[i])
			}
			b.WriteString(strings.Join(addresses, ","))
		} else {
			b.WriteString(encode(parameter.Value))
		}
	}
	return b.String()
}

// Encode percent-encodes a service query value. form matches PHP urlencode
// (spaces as + and escaped ~). Otherwise it matches RFC 3986 rawurlencode.
func Encode(value string, form bool) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch {
		case asciiAlphanumeric(rune(c)) || strings.ContainsRune("-_.", rune(c)) || c == '~' && !form:
			b.WriteByte(c)
		case c == ' ' && form:
			b.WriteByte('+')
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}
