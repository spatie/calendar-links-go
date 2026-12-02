# PHP parity fixtures

`php.json` and `zoneinfo/` are copied unchanged from `spatie/calendar-links-rust`
commit `d1e6d3c2e1c45f2cd2a0a3037bb2abb40864fdf9`, under its MIT license. They were generated against
`spatie/calendar-links` commit `a1590989934891fa79c145eb1108e42765218b17`.
The captured timezone files use IANA 2026f. The fixtures cover all four web
generators, raw ICS, ICS data URIs and named-timezone ICS.

`generate-fixtures.php` adapts the original generator's output directory.
With PHP 8.3 or newer using
the system timezone database, regenerate from this directory:

```sh
php generate-fixtures.php /path/to/calendar-links > php.json
```

That command also refreshes `zoneinfo/` from `/usr/share/zoneinfo`. Regenerate
the JSON and timezone files together. Tests load the captured bytes with
`time.LoadLocationFromTZData`, so host timezone updates do not change the
expected results.

The Go port verified regeneration with PHP 8.4.28 and system TZDB 2026f.
On Debian, install `tzdata-legacy` alongside `tzdata` to include aliases such
as `Japan` used by the fixtures.
