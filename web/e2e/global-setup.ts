import {
  acquireBuildLock,
  buildFixtureInChild,
  reusableBuild,
} from '../tools/playwright-build.mjs'

// Playwright's runner flushes stdout and stderr with write callbacks before it
// exits. A wrapped stream that drops them (consola, as an in-process Nuxt build
// leaves it) makes the runner exit 0 after failed tests.
const runnerWrites = [process.stdout.write, process.stderr.write]

// Builds the production fixture once; every worker serves it on its own port.
// The build runs in a child process so Nuxt never touches the runner's streams.
export default async function globalSetup() {
  acquireBuildLock()
  if (reusableBuild())
    console.log('[playwright] PLAYWRIGHT_REUSE_BUILD=1: reusing fixture build')
  else await buildFixtureInChild()
  if (
    process.stdout.write !== runnerWrites[0] ||
    process.stderr.write !== runnerWrites[1]
  ) {
    // Restore them first, or the runner cannot report this failure either.
    ;[process.stdout.write, process.stderr.write] = runnerWrites
    throw new Error('Global setup replaced the runner stdout/stderr writers')
  }
  process.env.PLAYWRIGHT_FIXTURE_PREBUILT = '1'
}
