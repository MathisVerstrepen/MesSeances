# Repository validation

## Setup

Run `make install` online once: application `go mod download`, existing npm installation/`nuxt prepare`, then pinned tools. `make install-tools` installs only gotestsum v1.13.0 and golangci-lint v2.16.0 into absolute repository `api/bin/`. `python3 scripts/validate.py install-tools --tool gotestsum` installs only the reporter, as Go CI does. Pins, module identity, embedded build Go version, and readable binary versions are verified; unverifiable, development, or wrong binaries block execution. No runtime `go run ...@version` fallback exists.

The application requires Go 1.26.0 or newer (the `go` line of `api/go.mod`). Its `toolchain` line pins the patch release that Go CI installs, `deploy/Dockerfile.api` builds with, and `govulncheck` scans: standard library vulnerabilities are reported for the Go that runs the scan, so bump all three together when a Go security release lands. Validation runs with `GOTOOLCHAIN=local`, so a local Go between those versions still passes preflight; tooling compilation may acquire Go 1.26+ during setup because golangci-lint v2.16.0 requires it. Application `api/go.mod`/`go.sum` are not tooling manifests. Validation requires Python 3.12+, Git, and a writable private artifact directory. Frontend checks require Node 22.23.1 and npm 10.9.8, matching verified CI versions. Install selected system prerequisites independently; the runner never uses sudo or repairs an environment.

Go CI separately installs the official prebuilt linter with `scripts/install-ci-golangci-lint.sh`. Its release archive cache is keyed by runner OS, architecture, version and installer hash. Every restored or downloaded archive must match the committed upstream SHA-256 checksum before extraction, and the executable version must match before use. A cache miss downloads with up to four retries for transient HTTP errors/timeouts, a 10-second connection timeout, a 45-second attempt timeout and a 180-second retry window. After exhausted transient HTTP/network failures, a single GitHub API request for the pinned architecture-specific release asset provides a fallback, bounded by `timeout 90s`. Both routes must pass the same committed checksum. CI supplies `GH_TOKEN` only to the installer step; tokens never enter arguments or the cache. Partial downloads are removed on failure; permanent HTTP errors and checksum/version failures stop installation. The verified archive is saved before lint runs, and `golangci-lint-action` uses `install-mode: none`. Lint failures are never retried or ignored. When upgrading the linter, update the validation pin, CI cache version and installer version/checksums/API asset IDs together. Local `make install-tools` behavior is unchanged.

The `CI tools cache` workflow uses the same setup action on pushes to `dev` and `main` to populate caches accessible to future PRs. PR-created caches alone are scoped to that PR's merge ref. Cache warming starts after this workflow is merged; an evicted or not-yet-populated cache still requires the bounded download path. Cold installation requires Bash, curl, gh, timeout, tar and sha256sum; a sustained outage of both download routes can still fail installation.

The same workflow warms the Go module and build cache (it downloads modules, builds gotestsum, compiles the unit, race and integration test binaries with `-run '^$'` so no test runs, and vets) and the npm download cache (`npm ci --ignore-scripts`). It saves them under the pushed branch, then `scripts/ci-prune-caches.sh` deletes that branch's superseded entries, only once the new entry is listed. Go CI and Frontend CI jobs never save caches: they restore through `.github/actions/restore-go-cache` and `.github/actions/restore-npm-cache`, feature PRs from `dev` or `main`, release PRs from `main` (warmed by each release merge). Go entries are keyed by Go version, `api/go.sum` and commit, restoring the newest match; npm entries by `web/package-lock.json`. A miss costs only compile or download time.

## Commands

```sh
make install
make preflight
make check
make test-go
make test-race
make lint
python3 scripts/validate.py run --check web-unit --check web-typecheck
python3 scripts/validate.py run --check go-unit --go-package ./internal/config --go-run '^Test'
PYTHONDONTWRITEBYTECODE=1 python3 scripts/validate.py run --check tooling-unit
```

`run` defaults to `format`, `go-unit`, `web-unit`, `go-lint`, `web-typecheck`, `web-lint`, then `build`. `tooling-unit`, `go-race`, and `go-integration` are opt-in. `--check` is repeatable and executes in canonical order, not option order. Unknown options/checks return usage exit 2; arbitrary shell commands and Go flags are unsupported. Relative `--go-package` and `--go-run` selectors are allowed only with one selected `go-unit` or `go-race` check. Canonical integration selection cannot be overridden. `make test` still runs Go and the current npm unit script; use `make check` for structured evidence for both.

Independent cheap checks continue after another fails or blocks. Build is blocked unless every selected default cheap check passed; explicit `--check build` checks only build prerequisites. Execution is sequential, especially Nuxt typecheck/build. Ensure no dev/watch/typecheck/build process concurrently mutates this worktree's Nuxt generated files; the runner is not a cross-process scheduler or lock manager.

`preflight` accepts the same bounded selection but launches no validation commands. A passed preflight means prerequisites ready, not tests passed. `preflight --browser-accounts` checks only browser prerequisites unless explicit `--check` options add other checks. Script resolves repository root independently of caller cwd.

## Playwright browser checks

`make install-browser` explicitly prepares pinned Chromium after npm setup.
`make test-browser` runs desktop/mobile frontend scenarios against an owned
loopback Nuxt fixture and synthetic API. It is separate from `make check` and
the structured runner; do not select an unsupported `web-browser` check.
See [browser testing](browser-testing.md) for CLI/skill setup, hydration
readiness, fixture lifecycle, report locations and coverage limits.

## Selected prerequisites

| Selection | Required prerequisites |
|---|---|
| All | Python 3.12+, Git repository identity, complete readable source snapshot, private writable evidence |
| Go unit/race/integration | Go minimum from `api/go.mod`, installed pinned gotestsum, offline selected package graph/cache |
| Go lint | Go, installed pinned golangci-lint, offline package graph/cache; not gotestsum |
| Go race | Additionally enabled CGO and an available Go-configured C compiler |
| Format | Make, gofmt, Node/npm and installed pinned Biome; no Go package graph |
| Web unit | Node/npm; existing native Node test script |
| Web typecheck | Node/npm, installed pinned Nuxt and vue-tsc |
| Web lint | Node/npm, installed pinned Oxlint |
| Build | Make, Go graph/cache, Node/npm and installed pinned Nuxt; not test/lint tools |
| Tooling unit | Existing Python unittest suite, Bash, jq, curl, tar, sha256sum, timeout (HTTP fixtures use loopback only) |
| Integration via Make | Reachable local Docker daemon, `postgres:18-alpine` image (pulled only if absent), adequate tmpfs memory; no host psql |
| Direct manual integration | Explicit disposable loopback PostgreSQL 18 URI, installed psql, reachable DB and database CREATE privilege (with CREATEDB, fixtures clone a migrated template database instead of migrating a schema per test) |
| Browser preflight | Node/global WebSocket, executable Chrome `--version`, existing default fixture/web services |

Prerequisites are deduplicated within an invocation, never reused from prior reports. Go probes use `go list -mod=readonly -tags=nodynamic -deps -test` for the selected graph, not compilation or test execution. Frontend probes inspect relevant installed package metadata/executables without running install or `nuxt prepare`. A missing prerequisite blocks affected checks only.

Go execution fixes `GOENV=off`, `GOTOOLCHAIN=local`, `GOPROXY=off`, `GOSUMDB=off`, empty `GOPRIVATE`, `GONOPROXY=none`, and `GOFLAGS=-mod=readonly`; `nodynamic` stays explicit argv. npm offline configuration and disabled Nuxt telemetry prevent dependency acquisition. This is not an OS network sandbox: local HTTP fixtures remain usable. Structured runs remove gotestsum environment overrides, account-browser/provider live opt-ins, and `TEST_DATABASE_URL` except during explicitly selected integration. Ordinary Go test caching remains enabled; cached event replay is counted without reusing a validation report.

## Integration and browser boundaries

### Umami retention schema contract

Run `make test-umami-retention` for the independent analytics retention suite.
It requires Python 3.12+ and reachable local Docker, prepares `postgres:15-alpine`
only if absent, and creates a uniquely named and labelled container with tmpfs
data, no published ports and no external network. Generated credentials stay in
the child environment. The suite never uses `DATABASE_URL`, `TEST_DATABASE_URL`,
Compose resources, persistent volumes or production data. Cleanup verifies test
ownership before removal and verifies absence afterwards, including on test
failure and SIGINT/SIGTERM. SIGKILL or Docker/host failure can leave a resource;
inspect its `messeances.umami-retention-test` ownership label before removal.

The suite executes the real `deploy/umami-retention.sql` against an independent
minimal fixture. It covers compatible column/nullability changes, optional
preserved tables, unknown-table/missing-column/type diagnostics, cleanup and
preservation across all nine analytics tables, inherited expiration, idempotence,
and transaction rollback on a later deletion failure. It is separate from
`make check` and runs in the `Umami retention / schema contract` CI job. Before an
Umami upgrade, also test the candidate's actual migrated schema in a disposable
database; the fixture verifies contract behavior rather than upstream migrations.

### Application PostgreSQL integration

Run canonical integration with an automatically owned disposable database:

```sh
make test-integration
# Equivalent explicit lifecycle; never enabled by ordinary preflight/check:
python3 scripts/validate.py run --check go-integration --disposable-database
```

The finite `--disposable-database` option is valid only for `run --check go-integration`. Other Go prerequisites must pass before creation. Docker server availability is checked, then the image is inspected; only an absent image triggers explicit `docker pull postgres:18-alpine` dependency setup (up to 300 seconds). Initial image download requires network access. Existing images are not refreshed or deleted. Go/npm execution remains offline. The daemon must publish loopback ports reachable from the runner; remote Docker hosts are not automatically forwarded or repaired.

Each invocation reserves a unique name and run label, creates a stopped container with `--pull=never`, maps `127.0.0.1::5432`, mounts `/var/lib/postgresql` as tmpfs (the PostgreSQL 18 data root), then captures and verifies its full container ID, exact name, label, and image before starting. Concurrent runs share neither container nor host port. No Compose project, persistent volume, existing database, or Docker prune is used. Generated password is supplied to Docker via environment-variable names without values in argv; the owned URL is injected only into the integration test child's private environment, ignoring inherited `TEST_DATABASE_URL` and libpq overrides. Docker administrators can inspect container credentials while it exists; the Docker daemon must be trusted.

Readiness uses the container's `psql` through `docker exec`, password via private environment, read-only server version/CREATE privilege query, and bounded connection/statement/process timeouts. No host psql is required. Create is bounded to 120 seconds, start to 60, readiness to 60 plus a final probe of at most 10, and other Docker operations to 30 each. Readiness retries only connection startup, never tests. Migration tests keep migrating their own schema step by step and remain authoritative for DDL/migration coverage and schema cleanup. Fixtures that only need the current schema use `internal/dbtest`: the first one of a run applies every migration, under an advisory lock, to a template database named `movieflow_template_` plus a prefix of the embedded migrations' fingerprint, and each test then gets its own `CREATE DATABASE movieflow_test_<random> TEMPLATE ...` clone (tens of milliseconds instead of about a second of migrations), dropped with `WITH (FORCE)` at cleanup. Without the CREATEDB attribute, as in a direct manual URI that only grants schema creation, fixtures fall back to migrating a fresh schema each. Templates are kept for reuse; on a direct-mode server, drop stale ones after `ALTER DATABASE ... IS_TEMPLATE false`. Integration tests need enough memory for their tmpfs database; no filesystem-backed fallback is inferred.

Disposal stops the active test process group first, re-verifies exact ownership, removes only that full container ID with `docker rm --force`, then separately verifies absence. A failed inspect is not proof of absence: a successful exact-name container listing must confirm none. Cleanup runs on success, failed tests, create/start/readiness errors, and SIGINT/SIGTERM. Signals during create are deferred until its bounded completion/ID acquisition to avoid killing the client while Docker creates the container; missing ID is recovered only through verified exact name/label/image. Repeated signals are ignored during bounded cleanup/finalization. Cleanup can take up to five 30-second Docker operations. Cleanup failure makes an otherwise successful run nonzero, while original failed test/signal exit is preserved. Lifecycle argv, timestamps, real exits, private logs, owned identity, and cleanup disposition appear in `database_lifecycle` in the existing report; passwords/URLs and full Docker environment inspection never do.

SIGKILL, host failure, Docker daemon loss, or a create request still unresolved after its timeout cannot guarantee disposal. Inspect `database_lifecycle.name`, `label`, and `container_id` and verify exact ownership before manual removal; never prune resources or delete unrelated containers/volumes. Failed or unverifiable cleanup is reported, not silently treated as success.

Direct manual selection remains separate: configure `TEST_DATABASE_URL` for an approved disposable loopback PostgreSQL 18 database and host psql, then use:

```sh
python3 scripts/validate.py preflight --check go-integration
python3 scripts/validate.py run --check go-integration
```

Supported URI schemes are `postgres`/`postgresql`, with username, nonempty database, loopback host (`localhost` or loopback IP), optional port, and optional `sslmode` only. Unsupported/malformed options block rather than guessing. Credentials are passed through private child libpq environment, never argv or metadata. Probe disables implicit password/service files and conflicting ambient libpq settings; `psql -X -w` reads server version and CREATE privilege with bounded read-only queries. This mode never creates/disposes a container or drops the operator's database. Ordinary preflight never creates schemas, applies migrations, resets fixtures, or starts PostgreSQL.

Canonical packages, in existing CI order:

```text
./internal/database ./internal/publicmoviepg ./internal/schedulepg ./internal/enrichment ./internal/synccontrol ./internal/syncschedule ./internal/shortlink ./internal/accounts ./internal/accountmail ./cmd/api ./internal/dbtest ./internal/senscritique ./internal/ratings ./internal/dataquality
```

Command retains `-tags=nodynamic -run Integration$ -count=1`. This intentionally matches existing CI, not every integration package in the repository. Existing account-specific commands remain separate. On release PRs, `Go CI / checks` skips `make test-go`, since `make test-race` runs the same tests with the race detector. Go CI prepares application dependencies and gotestsum online, then runs the same self-managed Make target without a fixed-port service, inherited database URL, or host-psql installation. Missing Docker/Python prerequisites fail visibly, never trigger sudo or silent system-package installation.

```sh
python3 scripts/validate.py preflight --browser-accounts
```

This optional readiness check starts nothing and runs no scenarios. It checks Chrome version, Node WebSocket, API `/healthz`, synthetic mailbox GET with `X-Browser-Harness: 1`, and anonymous web `/api/v1/auth/session` on fixed `127.0.0.1:18089`/`127.0.0.1:13009`. Requests have bounded bodies/timeouts, no proxies, redirects, or cookie persistence. Response bodies are inspected only in memory. Missing services block readiness. No claim covers custom ports, self-mocking SPA/watchlist modes, screenshot authentication, browser acceptance, or migration correctness. Follow the [accounts validation runbook](accounts.md#validation) for separate service preparation and scenario commands.

## Evidence and exits

Every invocation creates unique `tmp/validation/<UTC timestamp>-<UUID>/`. Run directories are mode 0700; report/log/JSONL/JUnit files are mode 0600 with umask 077. Evidence is ignored and local. `report.json` is atomically updated after commands and finalized with schema version 1, kind, selection, exact argv/cwd, timestamps/durations, prerequisite references, versions, real subprocess exits, normalized signal exits, counts, artifacts, and source/index fingerprints. No shared latest file, report overwrite, retry-to-green, automatic evidence reuse, or CI artifact upload exists. Report does not hash itself.

Metadata includes only safe allowlisted runtime/environment facts. It excludes database URI/identity, credentials, credential hashes, arbitrary environment dumps, captured output, raw exception messages, dynamic subtest names/reasons, and HTTP bodies/cookies. Complete child output stays in private stdout/stderr logs; treat raw evidence as potentially sensitive even when metadata is safe. Do not upload raw logs or traces without explicit inspection and authorization. Console gives status and exact report path, not child output.

Failed, launched `go-integration` checks additionally print sanitized failing package and top-level test identifiers from existing JSONL. Packages must exactly match the canonical integration selection; console uses repository-owned relative paths. Test names must be ASCII Go `Test` identifiers no longer than 128 characters; subtest names and raw output are never printed. Identifiers are deduplicated and sorted, with at most 20 tests and a fixed cap marker. Scanning is limited to 1 MiB per line and 64 MiB total. Partial JSONL can identify failures without complete JUnit evidence; malformed, missing, unreadable or oversized JSONL produces a fixed safe fallback. Diagnostics do not change check status, actual exit codes, report schema, private evidence, or database cleanup.

| Status | Meaning |
|---|---|
| `passed` | Command exit zero, required complete evidence, meaningful selected test coverage (or successful non-test check) |
| `failed` | Nonzero child exit/signal, or invalid/incomplete evidence even if child exited zero |
| `skipped` | Not selected, preflight-only command, or all selected tests skipped/todo; reason distinguishes them |
| `blocked` | Missing prerequisites/snapshot, dependent build withheld, source boundary mismatch, or interruption |
| `zero-selected` | Successful complete test evidence but no selected top-level tests; never a pass |

Only all selected checks passed can produce a passed validation. Aggregate precedence is failed, blocked, zero-selected, then skipped/noncoverage. Runner returns first observed nonzero check exit in canonical order; blocked/zero-selected/all-skipped/source-change without child failure return 1. Usage errors return 2. Interrupts stop active child process group, finalize available evidence, block remaining checks, and return 130/143. Make may return wrapper exit 2 after runner failure; `checks[].returncode` preserves underlying child exit, including zero when evidence or zero-selection gates reject it.

Go counts come from complete JSONL, not console summaries or JUnit totals. Unique top-level functions, subtests, and package results have separate pass/fail/skip totals. Their sum is not distinct leaf-test coverage. Packages without tests still need terminal events; globally zero tests is not success. Successful Go checks require terminal events and parseable JUnit recognized root. Failed commands retain partial/missing artifacts and actual exit. Web counts are native Node TAP counters (tests/suites/pass/fail/cancelled/skipped/todo); tooling counts use unittest's terminal count/disposition. Lint, format, typecheck, and build have null test counts.

## Manual evidence verification

Before consuming an existing report, inspect its final status, actual exits, selected check IDs/argv/cwd, prerequisite dispositions, expected pins/runtime versions, count categories, and every required artifact's existence/completeness/size/SHA-256. Compare relevant environment facts and both source/index fingerprints against current worktree. A different selection or environment is not equivalent evidence.

Snapshot covers union of HEAD-tracked, index-tracked, and non-ignored untracked paths using NUL-safe Git enumeration. It hashes length-delimited relative path, file type/executable mode, streamed content digest, deletion markers, and symlink text without following external targets; index-stage metadata is hashed separately. Tracked ignored files remain included. Ignored untracked binaries, node_modules, generated Nuxt files, dotenv, reports, and agent state are excluded. Git failures/unreadable content block, never degrade to HEAD-only evidence. Start/end mismatch blocks apparent pass unless an executed check already failed. Matching boundaries do not prove immutability during the run or authorize automatic reuse. Choose missing coverage manually; do not rerun a complete gate merely because ownership changed.
