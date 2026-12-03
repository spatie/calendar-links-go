# Generate add-to-calendar links for Google, Yahoo, Outlook and iCal

[![Latest version](https://img.shields.io/github/v/release/spatie/calendar-links-go?style=flat-square)](https://github.com/spatie/calendar-links-go/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/spatie/calendar-links-go/ci.yml?branch=main&style=flat-square)](https://github.com/spatie/calendar-links-go/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/spatie/calendar-links-go.svg)](https://pkg.go.dev/github.com/spatie/calendar-links-go)

Using this package, you can generate links to add events to calendar systems. Here's a quick example:

```go
func showCalendarLink() error {
	zone, err := time.LoadLocation("Europe/Brussels")
	if err != nil {
		return err
	}
	link, err := calendarlinks.New("Birthday party",
		time.Date(2027, 3, 15, 10, 0, 0, 0, zone),
		time.Date(2027, 3, 15, 17, 0, 0, 0, zone))
	if err != nil {
		return err
	}
	fmt.Println(link.Google())
	return nil
}
```

This outputs:

```text
https://calendar.google.com/calendar/render?action=TEMPLATE&dates=20270315T100000/20270315T170000&ctz=Europe/Brussels&text=Birthday+party
```

Import `github.com/spatie/calendar-links-go` as `calendarlinks`, alongside `fmt` and `time`. Google, Yahoo, Outlook and Office 365 links are supported, along with ICS files for Apple Calendar and other clients. There are no external dependencies.

## Support us

[<img src="https://spatie.be/github-ad-image/calendar-links-go.jpg" alt="Support Spatie's open source work" width="419px" />](https://spatie.be/github-ad-click/calendar-links-go)

We invest a lot of resources into creating [best in class open source packages](https://spatie.be/open-source). You can support us by [buying one of our paid products](https://spatie.be/open-source/support-us).

We highly appreciate you sending us a postcard from your hometown, mentioning which of our package(s) you are using. You'll find our address on [our contact page](https://spatie.be/about-us). We publish all received postcards on [our virtual postcard wall](https://spatie.be/open-source/postcards).

## Installation

Requires Go 1.27 or newer:

```sh
go get github.com/spatie/calendar-links-go@v0.1.0
```

## Usage

```go
func showCalendarFormats(link *calendarlinks.Link) error {
	link.Description = "A full day of hands-on testing. Bring a laptop."
	link.Address = "Samberstraat 69D, 2060 Antwerp, Belgium"

	fmt.Println(link.Google())
	fmt.Println(link.Yahoo())
	fmt.Println(link.WebOutlook())
	fmt.Println(link.WebOffice())

	body, err := link.FormatWith(calendarlinks.ICS{Format: calendarlinks.FormatFile})
	if err != nil {
		return err
	}
	fmt.Println(body)
	return nil
}
```

All documentation is available [on our documentation site](https://spatie.be/docs/calendar-links-go/v1/introduction) and in [`docs/`](docs).

### All-day events

You can create an all-day event for a number of days:

```go
func holiday(from time.Time) (*calendarlinks.Link, error) {
	return calendarlinks.NewAllDay("Holiday", from, 5)
}
```

Use `NewAllDayRange` to pass inclusive start and end dates instead.

## Testing

```sh
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
go test -race ./...
```

## Changelog

Please see [CHANGELOG](CHANGELOG.md) for more information on what has changed recently.

## Contributing

Please see [CONTRIBUTING](CONTRIBUTING.md) for details. Coding agents should read [AGENTS.md](AGENTS.md) and load the relevant skills in `.agents/skills/`.

## Security vulnerabilities

Please review [our security policy](SECURITY.md) on how to report security vulnerabilities.

## Credits

- [Sebastian De Deyne](https://github.com/sebastiandedeyne)
- [Freek Van der Herten](https://github.com/freekmurze)
- [All contributors](https://github.com/spatie/calendar-links-go/graphs/contributors)

## License

The MIT License (MIT). Please see [License File](LICENSE.md) for more information.
