---
title: Installation and setup
weight: 2
---

Requires Go 1.27 or newer. Add the module to your application:

```sh
go get github.com/spatie/calendar-links-go@v0.1.0
```

Import the package as `calendarlinks`:

```go
import calendarlinks "github.com/spatie/calendar-links-go"
```

There are no third-party dependencies or external binaries. Named locations use Go's timezone database. If your deployment has no system timezone files, import `_ "time/tzdata"` in your application to embed Go's database, or deploy the system zoneinfo files. Keep the database up to date when governments change timezone rules.
