import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

const config = fileURLToPath(new URL('../lighthouserc.cjs', import.meta.url))

function loadConfig(chromeBin: string, path: string) {
  return spawnSync(
    process.execPath,
    [
      '-e',
      `console.log(require(${JSON.stringify(config)}).ci.collect.chromePath)`,
    ],
    {
      env: { CHROME_BIN: chromeBin, PATH: path },
      timeout: 10000,
      encoding: 'utf8',
    },
  )
}

test('Lighthouse receives a Chrome path from a command name or a path', () => {
  const directory = mkdtempSync(join(tmpdir(), 'lighthouse-config-'))
  try {
    const chrome = join(directory, 'fake-chrome')
    writeFileSync(chrome, '#!/bin/sh\n')
    chmodSync(chrome, 0o755)

    assert.equal(loadConfig('fake-chrome', directory).stdout.trim(), chrome)
    assert.equal(loadConfig(chrome, '').stdout.trim(), chrome)

    const missing = loadConfig('missing-chrome', directory)
    assert.notEqual(missing.status, 0)
    assert.match(
      missing.stderr,
      /CHROME_BIN is not executable: missing-chrome/u,
    )
  } finally {
    rmSync(directory, { recursive: true, force: true })
  }
})
