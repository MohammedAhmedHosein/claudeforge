#!/bin/sh
# Every check a commit must pass. Exits non-zero on the first failure.
set -eu
cd "$(dirname "$0")/.."
unformatted="$(gofmt -l .)"
if [ -n "$unformatted" ]; then echo "not gofmt-formatted:"; echo "$unformatted"; exit 1; fi
go vet ./...
go test -count=1 ./... | grep -v "no test files" || true
go test -count=1 ./... >/dev/null
echo "check: all passed"
