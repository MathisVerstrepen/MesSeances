import assert from 'node:assert/strict'
import test from 'node:test'
import {
  adminDataQualitySourceLink,
  adminDataQualityView,
  adminDataQualityViews,
  countAdminDataQuality,
  groupAdminDataQualityAlerts,
} from '../app/utils/adminDataQuality.ts'
import { dataQuality } from './helpers/adminDataQuality.ts'

test('alerts follow their checks, without those that found nothing', () => {
  assert.deepEqual(
    groupAdminDataQualityAlerts(dataQuality(), 'toutes').map(
      ({ check, alerts }) => [check.key, alerts.map(({ id }) => id)],
    ),
    [
      ['emptying', ['1', '2']],
      ['few_showtimes', ['3', '4']],
      ['double_booked_room', ['5']],
      ['no_booking_link', ['6']],
    ],
  )
})

test('each view counts what it lists', () => {
  assert.deepEqual(
    adminDataQualityViews.map(({ value }) => [
      value,
      countAdminDataQuality(dataQuality(), value),
    ]),
    [
      ['toutes', 6],
      ['importantes', 2],
      ['a-verifier', 3],
      ['information', 1],
      ['ecartees', 2],
    ],
  )
  assert.deepEqual(groupAdminDataQualityAlerts(dataQuality(), 'ecartees'), [])
})

test('an unknown view of the address shows every alert', () => {
  assert.equal(adminDataQualityView('ecartees'), 'ecartees')
  for (const value of ['x', null, undefined, ['importantes']])
    assert.equal(adminDataQualityView(value), 'toutes')
})

test('the source of a cinema that disappeared is on the page of the syncs', () => {
  const [listed, gone] = dataQuality().alerts
  assert.ok(listed && gone)
  assert.deepEqual(adminDataQualitySourceLink(listed), {
    path: '/admin/sync-sources',
    query: { cinema: 'cotecine-4019' },
  })
  assert.deepEqual(adminDataQualitySourceLink(gone), {
    path: '/admin/sync',
    query: { source: 'pathe' },
  })
})
