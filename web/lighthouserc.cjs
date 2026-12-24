const { accessSync, constants, statSync } = require('node:fs')
const { delimiter, join, resolve } = require('node:path')

const defaultUrl = 'http://localhost:3000/'
const targetUrl = process.env.URL ?? defaultUrl
const runsInput = process.env.RUNS ?? '3'
const numberOfRuns = Number(runsInput)

let parsedUrl
try {
  parsedUrl = new URL(targetUrl)
} catch {
  throw new Error(`Invalid Lighthouse target URL: ${targetUrl}`)
}

if (!['http:', 'https:'].includes(parsedUrl.protocol)) {
  throw new Error('Lighthouse target URL must use HTTP or HTTPS')
}

if (!Number.isInteger(numberOfRuns) || numberOfRuns < 1) {
  throw new Error(
    `Lighthouse run count must be a positive integer: ${runsInput}`,
  )
}

const collect = {
  url: [parsedUrl.href],
  numberOfRuns,
  settings: {
    formFactor: 'mobile',
    onlyCategories: ['performance'],
  },
}

// Lighthouse CI needs a file path, while CHROME_BIN may be a command name.
function resolveExecutable(command) {
  const candidates = command.includes('/')
    ? [resolve(command)]
    : (process.env.PATH ?? '')
        .split(delimiter)
        .filter(Boolean)
        .map((directory) => join(directory, command))
  const path = candidates.find((candidate) => {
    try {
      accessSync(candidate, constants.X_OK)
      return statSync(candidate).isFile()
    } catch {
      return false
    }
  })
  if (!path) throw new Error(`CHROME_BIN is not executable: ${command}`)
  return path
}

if (process.env.CHROME_BIN) {
  collect.chromePath = resolveExecutable(process.env.CHROME_BIN)
}

module.exports = {
  ci: {
    collect,
    assert: {
      assertions: {
        'largest-contentful-paint': [
          'error',
          { aggregationMethod: 'median-run', maxNumericValue: 2500 },
        ],
        'cumulative-layout-shift': [
          'error',
          {
            aggregationMethod: 'median-run',
            maxNumericValue: 0.09999999999999999,
          },
        ],
        'total-blocking-time': [
          'error',
          { aggregationMethod: 'median-run', maxNumericValue: 200 },
        ],
      },
    },
    upload: {
      target: 'filesystem',
      outputDir: '.lighthouseci/reports',
    },
  },
}
