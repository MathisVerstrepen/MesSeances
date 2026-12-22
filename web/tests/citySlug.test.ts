import assert from 'node:assert/strict'
import test from 'node:test'
import { canonicalCitySlugRedirect } from '../app/utils/citySlug.ts'

test('legacy hash-suffixed city slugs redirect to the merged city slug', () => {
  assert.equal(canonicalCitySlugRedirect('nimes--2e986d36', 'nimes'), 'nimes')
  assert.equal(canonicalCitySlugRedirect('nimes--deadbeef', ' nimes '), 'nimes')
  assert.equal(canonicalCitySlugRedirect('nimes', 'nimes'), null)
  assert.equal(canonicalCitySlugRedirect('nimes', undefined), null)
  assert.equal(canonicalCitySlugRedirect('nimes', null), null)
  assert.equal(canonicalCitySlugRedirect('nimes', '  '), null)
})
