import assert from 'node:assert/strict'
import test from 'node:test'
import { activityTheaterGroups } from '../app/utils/activityTheaters.ts'

const catalog = [
  {
    id: 'ugc-2',
    slug: 'ugc-lille',
    name: 'UGC',
    city: 'Lille',
    provider: 'ugc',
  },
  {
    id: 'ugc-1',
    slug: 'ugc-cite',
    name: 'UGC Ciné Cité',
    city: 'Lille',
    provider: 'ugc',
  },
  {
    id: 'mk2-1',
    slug: 'mk2-bastille',
    name: 'MK2 Bastille',
    city: 'Paris',
    provider: 'mk2',
  },
  {
    id: 'cgr-1',
    slug: 'cgr-evry',
    name: 'CGR Évry',
    city: 'Évry',
    provider: 'cgr',
  },
  {
    id: 'other',
    slug: 'other',
    name: 'Le Méliès',
    city: 'Arras',
    provider: 'scare',
  },
  {
    id: 'nocity',
    slug: 'nocity',
    name: 'Plein air',
    city: ' ',
    provider: 'scare',
  },
] as const

test('groups selected cinemas by city in French order, followed or hidden', () => {
  const groups = activityTheaterGroups(
    catalog,
    new Set(['ugc-1', 'cgr-1', 'gone', 'nocity']),
    new Set(['ugc-2', 'mk2-1']),
  )
  assert.deepEqual(
    groups.map((group) => group.city),
    ['Autres', 'Évry', 'Lille', 'Paris'],
  )
  assert.deepEqual(groups[2]!.theaters, [
    {
      id: 'ugc-1',
      slug: 'ugc-cite',
      displayName: 'UGC Ciné Cité',
      provider: 'ugc',
      followed: true,
    },
    // A brand-only name gets its city, as everywhere else.
    {
      id: 'ugc-2',
      slug: 'ugc-lille',
      displayName: 'UGC Lille',
      provider: 'ugc',
      followed: false,
    },
  ])
  // Unselected cinemas and selected ones missing from the catalog are left out.
  assert.ok(
    groups.every((group) =>
      group.theaters.every((row) => row.id !== 'other' && row.id !== 'gone'),
    ),
  )
})

test('every search term matches the name or city, accents and case ignored', () => {
  const ids = (query: string) =>
    activityTheaterGroups(
      catalog,
      new Set(['ugc-1', 'ugc-2', 'cgr-1']),
      new Set(['mk2-1']),
      query,
    ).flatMap((group) => group.theaters.map((row) => row.id))
  assert.deepEqual(ids('evry'), ['cgr-1'])
  assert.deepEqual(ids('  LILLE cite '), ['ugc-1'])
  assert.deepEqual(ids('bastille'), ['mk2-1'])
  assert.deepEqual(ids('meliès'), [])
  assert.deepEqual(ids(''), ['cgr-1', 'ugc-1', 'ugc-2', 'mk2-1'])
})
