# Playwright browser workflow

Movieflow uses pinned `@playwright/test@1.66.1` for repeatable regression tests
and [Microsoft Playwright CLI](https://github.com/microsoft/playwright-cli)
with its official `playwright-cli` skill for agent exploration. Existing tests
are the first source of browser coverage; extend them when a new scenario
should remain repeatable. Do not recreate temporary CDP clients or use fixed
sleeps to establish readiness.

## Setup and regression tests

From the repository root, prepare dependencies explicitly:

```sh
npm --prefix web ci
make install-browser
make test-browser
# Focused feedback; Chromium desktop only.
npm --prefix web run test:browser -- --project=desktop e2e/cinema.spec.ts
```

Linux CI installs only Chromium's headless shell and its system libraries
(`npx --no-install playwright install --with-deps --only-shell chromium` in
`web/`) while it builds the fixture with `node tools/playwright-build.mjs` in
parallel, then runs each shard with `PLAYWRIGHT_REUSE_BUILD=1`. Local checks do
not install dependencies automatically. `Frontend CI / browser` runs this suite
in four shards on same-repository release PRs from `dev` to `main`. With `CI`
set, the suite records no traces and writes no HTML report, because CI uploads
no artifacts (tracing every test cost 8-20% of a shard); reproduce a CI failure
locally, where traces are kept on failure.

Browser package scripts invoke the repository's local Playwright CLI directly.
The Makefile checks that Playwright Test, Playwright and Playwright Core match
the pinned version before installing browsers or running scenarios. Missing or
stale dependencies require the explicit npm setup above; browser commands do
not fetch missing npm packages or fall back to a system-wide executable.

If `make install-browser` fails with `TypeError: onExit is not a function`,
check whether `web/node_modules/.bin/playwright` exists. An older dependency
tree can leave this entry missing while a system `playwright` still exists on
PATH. Refresh this workspace with `npm --prefix web ci`, then retry
`make install-browser`. Stop workspace dev/watch processes before a clean npm
reinstall; it replaces `node_modules` and runs Nuxt preparation. Do not upgrade
the system Playwright package to repair a missing project dependency.

Global setup builds the application once in production mode under
`web/node_modules/.cache/playwright-build/` (preset `node-listener`, fixture
readiness plugin included); it does not rewrite the developer's `.nuxt` or
`.output` directories. The build runs in a child process
(`node tools/playwright-build.mjs`): Nuxt's Vite builder leaves stdout and
stderr wrapped by consola, whose writes drop callbacks, and Playwright's runner
waits on one before exiting, so an in-process build made failed runs exit 0.
Global setup fails if the runner's stdout/stderr writers were replaced. Each Playwright worker then starts its own loopback
fixture server (`tools/playwright-server.mjs`) on ephemeral ports: a synthetic
API plus the built Nuxt listener, which also proxies `/api` to the synthetic
API as the dev proxy did. Scenario state is therefore per worker and tests run
fully in parallel (`fullyParallel`, half the CPU cores locally, 2 workers per
CI shard; override with `--workers`). Four workers on the 4-vCPU runners saved
only about 15% and exposed timing races, so CI keeps two. A worker's server stops with the worker,
or when its IPC channel disconnects. A lock file next to the build directory
makes a second concurrent suite in the same worktree fail fast instead of
overwriting the build.

For focused local loops, `PLAYWRIGHT_REUSE_BUILD=1` skips the build when one
already exists; it does not detect source changes, so rebuild after editing
application code. The build disables the type checker and Oxc tsconfig
discovery so it does not depend on `.nuxt/tsconfig.json`. Run normal
typecheck separately for application types. A fixture-only Nuxt
`app:mounted` marker lets interactions wait for hydration without sleeps.
Loading-state scenarios use `hold` modes instead of fixed delays: the
synthetic API keeps the response until the test posts
`/__playwright/release`, and a scenario reset releases anything still held.
Scroll-restoration scenarios whose SSR and client requests both need latency
use one shared transport delay (`transportDelayMs`).

Coverage includes SSR cinema identity and listings, the films tab and search,
back/forward navigation, a missing cinema's SSR 404, and rejection of synthetic
admin credentials. Each scenario runs at desktop and mobile widths. Browser
errors, external requests and unmocked API requests fail the suite. Browser
HTTP(S) egress is also blocked by a loopback proxy with Chromium's loopback
bypass, and service workers are disabled. These are frontend checks against
mocked responses: they do not prove Go, PostgreSQL, provider ingestion, real
admin authorization or account integration. Keep existing integration gates
and the [accounts runbook](accounts.md#validation) for those requirements.
The fixture reads no deployment dotenv, starts no Go API/database, and has
empty internal authentication and analytics configuration.

Watched-film acceptance runs with `npm --prefix web run test:browser --
e2e/watched.spec.ts` at both configured widths. Its synthetic private snapshots
default to empty for existing complete-account scenarios. The watched scenarios
cover all six saved section policies, canonical detail controls and management,
atomic watchlist removal, private lifecycle/conflict recovery, retained history
badges and sequential full-query pagination (including hidden-only public
pages). Successful detail/settings checks retain desktop/mobile screenshots.
Private caches begin synchronization after hydration, never in SSR payloads.

## CLI exploration with the official skill

The global OpenCode setup uses `@playwright/cli@0.1.22` and Microsoft's
`skills/playwright-cli` at commit
`b85c7a736bb473bf55b584e54a09ffa698d6d871`, installed under
`~/.config/opencode/skills/playwright-cli/`. `UPSTREAM.md` records provenance
and `LICENSE` preserves the upstream license. OpenCode browser roles must
load `playwright-cli` before browser work. Restart OpenCode after installation
or permission changes. On another machine, install the pinned CLI:

```sh
npm install --global @playwright/cli@0.1.22
playwright-cli --help
```

Install the official skill in the agent's discovered skills directory,
retaining its references and license. Microsoft's `playwright-cli install
--skills` is also available; verify the resulting destination for the agent.
The CLI browser uses local Chrome in the example below; the test suite uses
its pinned downloaded Chromium independently.

For exploration, start only the repository fixture in one terminal:

```sh
npm --prefix web run test:browser:server
```

In another terminal, create a unique session owned by this task. Do not
attach to another browser or close all sessions. Keep screenshots, snapshots
and traces private and ignored; use synthetic credentials only:

```sh
umask 077
mkdir -p tmp/playwright
PLAYWRIGHT_CLI_SESSION="movieflow-$(date +%s)-$$"
export PLAYWRIGHT_CLI_SESSION
playwright-cli open http://127.0.0.1:13400/cinema/cinema-playwright --browser=chrome
# Read the snapshot; wait for the fixture hydration marker before interactions.
playwright-cli run-code "async page => await page.locator('html[data-playwright-ready=true]').waitFor()"
playwright-cli snapshot --depth=4
playwright-cli find Films
# Use refs from this session's latest snapshot or a stable role locator.
playwright-cli click "getByRole('navigation', { name: 'Vue de la programmation' }).getByRole('link', { name: 'Films', exact: true })"
playwright-cli console error
playwright-cli screenshot --filename=tmp/playwright/cli-cinema.png
playwright-cli close
```

The standalone fixture listens on port 13400 (`PLAYWRIGHT_PORT` selects
another, `0` an ephemeral one) and builds the production fixture first unless
`PLAYWRIGHT_REUSE_BUILD=1` finds an existing build. Stop the fixture with
Ctrl-C in its terminal when finished. `--headed` is
optional. CLI exploration and the automated suite must use different fixture
ports if run concurrently; the suite itself uses ephemeral ports. Unlike the automated suite, manual CLI exploration
does not install its browser routing/egress guards; stay on the synthetic
fixture and do not follow external booking or footer links. Turn discoveries
into tracked `web/e2e/*.spec.ts` tests rather than leaving one-off scripts.

## Evidence and debugging

HTML reports and screenshots live under ignored `tmp/playwright/`. Traces
and failure screenshots are retained only for failed tests; successful
cinema layout tests retain desktop/mobile screenshots for inspection. Files
are created with a private umask. Open reports or traces locally:

```sh
npm --prefix web run test:browser:report
cd web
npx --no-install playwright show-trace ../tmp/playwright/results/<scenario>/trace.zip
```

Browser results are separate from the structured runner's `report.json`:
record the exact browser command, exit, selected scenarios and source scope.
The existing runner does not accept a `web-browser` check. Reuse relevant
verified canonical evidence after checking coverage, observed exits, artifact
completeness and source boundaries; ownership changes alone do not invalidate
it. A source fingerprint alone is not sufficient. Re-run affected checks
when code or assumptions change. Do not commit or upload private reports,
traces, snapshots, cookies or credentials.
