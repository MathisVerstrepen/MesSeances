import assert from 'node:assert/strict'
import test from 'node:test'
import { MAX_SEARCH_LENGTH, searchQueryValue } from '../app/utils/routeQuery.ts'

test('searches are trimmed and cut to the length the API accepts', () => {
  assert.equal(searchQueryValue('  Dune '), 'Dune')
  assert.equal(searchQueryValue(undefined), '')
  assert.equal(searchQueryValue(['a', 'b']), '')
  assert.equal(
    searchQueryValue('é'.repeat(MAX_SEARCH_LENGTH + 1)),
    'é'.repeat(MAX_SEARCH_LENGTH),
  )
  // A cut inside an emoji would leave half a character, which URLs refuse.
  const emojis = searchQueryValue('🎬'.repeat(MAX_SEARCH_LENGTH + 1))
  assert.equal([...emojis].length, MAX_SEARCH_LENGTH)
  assert.doesNotThrow(() => encodeURIComponent(emojis))
})
