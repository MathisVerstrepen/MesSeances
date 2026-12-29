import assert from 'node:assert/strict'
import test from 'node:test'
import {
  premiumCinemaLabel,
  roomLabel,
  roomName,
} from '../app/utils/premiumRooms.ts'

test('a premium room says so beside its name', () => {
  assert.equal(roomLabel('5', []), 'Salle 5')
  assert.equal(roomLabel('Salle 5', undefined), 'Salle 5')
  assert.equal(roomLabel('5', ['debate', 'premium_room']), 'Salle 5 · Premium')
  assert.equal(roomLabel('', ['premium_room']), 'Salle · Premium')
  assert.equal(roomName('VIP COCOON', ['premium_room']), 'VIP COCOON · Premium')
  assert.equal(roomName('5', ['debate']), '5')
})

test('a cinema is premium, or has premium rooms', () => {
  assert.equal(premiumCinemaLabel(undefined), '')
  assert.equal(
    premiumCinemaLabel({ rooms: 12, whole_cinema: true }),
    'Cinéma Premium',
  )
  assert.equal(
    premiumCinemaLabel({ rooms: 1, whole_cinema: false }),
    '1 salle Premium',
  )
  assert.equal(
    premiumCinemaLabel({ rooms: 3, whole_cinema: false }),
    '3 salles Premium',
  )
})
