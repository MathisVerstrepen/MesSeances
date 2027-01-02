import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'

test('every credited mark has its own logo, never the generic cinema icon', async () => {
  const page = await readFile(
    new URL('../app/pages/credits.vue', import.meta.url),
    'utf8',
  )
  const brands = [...page.matchAll(/\bbrand: '([^']+)'/g)].map(
    ([, brand]) => brand,
  )
  assert.ok(brands.includes('TicketingCiné'))
  assert.ok(brands.includes('SCARE'))
  assert.ok(!brands.includes('Cinéma'))
  // The brand is the list key and the heading id of its card.
  assert.equal(new Set(brands).size, brands.length)
})
