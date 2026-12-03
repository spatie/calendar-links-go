---
title: Testing
weight: 90
---

Run the tests and executable examples:

```sh
go test -race -count=1 ./...
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
go mod tidy -diff
go mod verify
```

Format code with `gofmt -w .`.

The suite checks all seven output forms against 44 PHP-generated fixtures. Captured IANA timezone files keep these checks independent of the host's timezone database. See `testdata/README.md` for provenance and regeneration instructions.

Additional tests cover invalid dates and options, atomic guest batches, custom generators, UTF-8 line folding, long all-day ranges and concurrent rendering. GitHub Actions runs the suite on Linux, macOS and Windows.
