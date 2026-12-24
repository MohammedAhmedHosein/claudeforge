# Contributing

Thanks for helping. Steelgate is a security-sensitive tool, so changes come with tests.

## Set up

```sh
git clone https://github.com/MohammedAhmedHosein/steelgate && cd steelgate
make build && ./bin/steelgate doctor
./scripts/check.sh     # gofmt, go vet and every test: must pass before each commit
./scripts/screenshots.sh  # rebuild the README images from the current code (needs Chrome, Pillow, sqlite3)
```

Go 1.24 or newer. `go test -tags integration ./internal/setup/` also runs the install round trip with the real `claude` CLI in a throwaway config folder.

## Rules

- **Policy changes need table cases.** A guard change adds the command it fixes to `internal/guard/guard_test.go` (and a case that must stay allowed, if it is near a false positive).
- **No claims without measurements.** Numbers in docs come from `steelgate bench` or a described live run.
- **Never weaken a test or a check to get green.**
- **Hooks stay fast and fail open.** No network calls in hooks. Measure hook latency if you add work to one.
- **No new dependencies** without a reason in the pull request. The binary must build with `CGO_ENABLED=0`.
- Conventional Commits (`feat:`, `fix:`, `docs:`, `test:`, `chore:`), one logical change per commit.

## Where things are

See [docs/architecture.md](docs/architecture.md) for the package map and [docs/adr](docs/adr) for the decisions behind it.
