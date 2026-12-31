# AGENTS.md

Shared instructions for coding agents working on Raven. Follow
[docs/CONTRIBUTING.md](docs/CONTRIBUTING.md) for the full contribution process.

## Project overview

Raven is OpenGovMail's mail store. It provides IMAP, LMTP delivery, SASL
authentication and socketmap lookups. Raven uses SQLite for mail data and
S3-compatible storage for attachments. See the [README](docs/README.md) for setup.
The Helm chart that deploys Raven lives in
[OpenGovMail/OpenGovMail](https://github.com/OpenGovMail/OpenGovMail).

## Repository layout

| Path | What it holds |
| --- | --- |
| `cmd/` | Entry points for `server`, `delivery`, `sasl` and `socketmap` |
| `internal/server/` | IMAP handlers, including authentication and message operations |
| `internal/delivery/` | LMTP delivery, message parsing and storage |
| `internal/sasl/` | SASL authentication |
| `internal/socketmap/` | Socketmap lookups |
| `internal/db/`, `internal/models/` | SQLite access and data models |
| `internal/blobstorage/` | Attachment storage |
| `internal/conf/`, `config/` | Configuration loading and configuration files |
| `test/` | Integration and end-to-end tests |
| `docs/` | Project documentation |
| `scripts/` | Helper scripts |

To trace an IMAP command, start at the dispatcher in
[internal/server/connection.go](internal/server/connection.go) and follow
the call to its handler. Unit tests sit alongside the Go code.

## Check a change

Before finishing, run the following checks from the repository root.
Use golangci-lint v2.6.2 to match CI. Review any edits from `make fmt`.

```sh
go mod tidy -diff
make fmt
make lint
make test
make test-race
make test-integration
make test-e2e
go test -tags=test -cover ./internal/server/auth
```

The tidy check must produce no diff. Coverage for `internal/server/auth`
must be at least 80%. See the [Makefile](Makefile) for target definitions.

### Test one area

While iterating, run tests by package path from the repository root. For example:

```sh
go test -tags=test ./internal/server/message/...
```

Some command-specific targets, including `make test-fetch`, can pass with
no matching tests. Check that the intended tests ran. Add `-v` to see their names.

## Code conventions

- Cite the relevant RFC section when changing protocol behaviour.
- Add a regression test for every fix. Confirm it fails before the fix and passes afterwards.
- Keep credentials and message contents out of logs, including errors and debug output.

## Database changes

Raven creates the per-user schema only when it creates a new database file.
There is no migration step. Editing the creation SQL leaves existing files
unchanged. Explain how the change affects existing databases, including any
upgrade steps, and check both an existing database and a fresh one.

## Documentation

- Update documentation in the same pull request as the change
  it describes.
- Update [README.md](docs/README.md) and configuration samples under
  `config/` when configuration or setup changes.
- Follow the documentation guidelines in
  [docs/CONTRIBUTING.md](docs/CONTRIBUTING.md).

## Commits and pull requests

- Use [Conventional Commits](https://www.conventionalcommits.org/), for example
  `fix(imap): handle quoted commas in envelope addresses`.
- Keep each pull request to one change. Fill in the [pull request template](.github/pull_request_template.md)
  and link the issue with `Closes #<number>`.
- Describe what changed, which checks you ran and what you could not verify.

## Releases

Publishing a GitHub release builds and pushes Raven's container images.
Only start a release when a maintainer explicitly asks.

## Security

- Report vulnerabilities privately as described in [docs/SECURITY.md](docs/SECURITY.md).
- Use `example.com` and fictional data in code, tests and documentation.
