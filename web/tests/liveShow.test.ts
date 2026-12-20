import assert from 'node:assert/strict'
import test from 'node:test'

import { liveShowKindLabel, liveShowLabel } from '../app/utils/liveShow.ts'

test('labels a live show by kind and institution', () => {
  assert.equal(
    liveShowLabel({ kind: 'theatre', institution: 'comedie-francaise' }),
    'Théâtre · Comédie-Française',
  )
  assert.equal(
    liveShowLabel({ kind: 'ballet', institution: 'royal-ballet-opera' }),
    'Ballet · Royal Ballet and Opera',
  )
  assert.equal(liveShowLabel({ kind: 'concert', institution: null }), 'Concert')
  assert.equal(
    liveShowKindLabel({ kind: 'opera', institution: 'opera-de-paris' }),
    'Opéra',
  )
})

test('labels nothing for a film', () => {
  assert.equal(liveShowLabel(null), '')
  assert.equal(liveShowLabel(undefined), '')
  assert.equal(liveShowKindLabel(null), '')
})
