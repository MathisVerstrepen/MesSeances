import assert from 'node:assert/strict'
import test from 'node:test'
import { ref } from 'vue'
import { useAdminAccountLookup } from '../app/composables/useAdminAccountLookup.ts'
import type { AdminAccountItem } from '../app/types/api.ts'
import {
  adminAccountStateLabels,
  cleanAdminAccountQuery,
  formatAdminAccountDate,
  formatAdminAccountLongDate,
  formatAdminAccountShortDate,
  nearAdminAccounts,
  splitAdminAccountMatch,
} from '../app/utils/adminAccounts.ts'
import { readAdminAccountShortcut } from '../app/utils/adminAccountShortcuts.ts'

const NOW = Date.parse('2026-12-26T12:00:00Z')

function account(
  email: string,
  daysAgo: number,
  overrides: Partial<AdminAccountItem> = {},
): AdminAccountItem {
  const created = new Date(NOW - daysAgo * 24 * 60 * 60 * 1000).toISOString()
  return {
    email,
    username: email.split('@')[0]!.replaceAll('.', '_'),
    state: 'complete',
    created_at: created,
    email_verified_at: created,
    has_password: true,
    google_linked: false,
    ...overrides,
  }
}

const list = [
  account('cleo@exemple.fr', 1, { has_password: false, google_linked: true }),
  account('sonia.k@exemple.fr', 2, {
    username: null,
    state: 'pending_email',
    email_verified_at: null,
  }),
  account('leo@exemple.fr', 7),
  account('ines@exemple.fr', 9, { google_linked: true }),
]
const open = (items = list) => useAdminAccountLookup(ref(items), ref(NOW))
const emails = (lookup: ReturnType<typeof open>) =>
  lookup.rows.value.map((item) => item.email.split('@')[0])

test('an address pasted from a mail client, a pseudo or a part of them finds the account', () => {
  for (const [typed, clean] of [
    ['  Leo@Exemple.fr ', 'leo@exemple.fr'],
    ['Léo Martin <leo@exemple.fr>', 'leo@exemple.fr'],
    ['"Martin, Léo" <Leo@exemple.fr>,', 'leo@exemple.fr'],
    ['mailto:leo@exemple.fr', 'leo@exemple.fr'],
    ['Léo <leo@ex', 'léo <leo@ex'],
    ['   ', ''],
  ] as const)
    assert.equal(cleanAdminAccountQuery(typed), clean)

  const lookup = open()
  lookup.search('SONIA')
  assert.deepEqual(emails(lookup), ['sonia.k'])
  lookup.search('exemple.fr')
  assert.equal(lookup.rows.value.length, 4)
  lookup.search('ines')
  assert.equal(lookup.current.value?.username, 'ines')
})

test('the record opened is the exact account before the first result', () => {
  const lookup = open()
  assert.equal(lookup.current.value?.email, 'cleo@exemple.fr')
  lookup.search('leo')
  assert.deepEqual(emails(lookup), ['cleo', 'leo'])
  assert.equal(lookup.current.value?.email, 'leo@exemple.fr')
  lookup.search('leo@')
  assert.equal(lookup.current.value?.email, 'cleo@exemple.fr')
  lookup.search('leo@exemple.fr')
  assert.equal(lookup.current.value?.email, 'leo@exemple.fr')
  lookup.search('')
  assert.equal(
    lookup.current.value?.email,
    'leo@exemple.fr',
    'clearing the search keeps the account open among the others',
  )
  assert.equal(lookup.rows.value.length, 4)
})

test('rows are followed one by one and stop at both ends', () => {
  const lookup = open()
  lookup.step(-1)
  assert.equal(lookup.current.value?.email, 'cleo@exemple.fr')
  for (const email of ['sonia.k', 'leo', 'ines', 'ines']) {
    lookup.step(1)
    assert.equal(lookup.current.value?.email, `${email}@exemple.fr`)
  }
  lookup.search('nobody')
  lookup.step(1)
  assert.equal(lookup.current.value, null)
})

test('tabs count the results of the search and filters add up', () => {
  const lookup = open()
  assert.deepEqual(lookup.counts.value, { all: 4, week: 2, incomplete: 1 })
  lookup.view.value = 'week'
  assert.deepEqual(emails(lookup), ['cleo', 'sonia.k'])
  lookup.method.value = 'google'
  assert.deepEqual(emails(lookup), ['cleo'])
  lookup.view.value = 'incomplete'
  assert.deepEqual(emails(lookup), [])
  assert.equal(lookup.unknown.value, false, 'the filters hide them')
  assert.equal(lookup.current.value, null)
  lookup.resetFilters()
  assert.equal(lookup.rows.value.length, 4)
  lookup.method.value = 'password'
  assert.deepEqual(emails(lookup), ['sonia.k', 'leo', 'ines'])
  lookup.search('leo')
  assert.deepEqual(lookup.counts.value, { all: 2, week: 1, incomplete: 0 })
})

test('an unknown address proposes the accounts that start the same way, whatever the filters', () => {
  const lookup = open()
  lookup.view.value = 'incomplete'
  lookup.search('ines@gmail.exemple')
  assert.equal(lookup.unknown.value, true)
  assert.deepEqual(emails(lookup), ['ines'])
  assert.equal(lookup.current.value?.email, 'ines@exemple.fr')
  assert.deepEqual(lookup.counts.value, { all: 0, week: 0, incomplete: 0 })
  lookup.search('zoe@gmail.exemple')
  assert.deepEqual(emails(lookup), [])
  assert.deepEqual(nearAdminAccounts(list, 'le@gmail.exemple'), [])
  assert.deepEqual(
    nearAdminAccounts(list, 'sonia.k@gmail.exemple').map((item) => item.email),
    ['sonia.k@exemple.fr'],
  )
})

test('each column sorts both ways, with missing values last and the open record kept', () => {
  const lookup = open()
  for (const [key, first, second] of [
    [
      'email',
      ['cleo', 'ines', 'leo', 'sonia.k'],
      ['sonia.k', 'leo', 'ines', 'cleo'],
    ],
    [
      'username',
      ['cleo', 'ines', 'leo', 'sonia.k'],
      ['leo', 'ines', 'cleo', 'sonia.k'],
    ],
    [
      'verified',
      ['cleo', 'leo', 'ines', 'sonia.k'],
      ['ines', 'leo', 'cleo', 'sonia.k'],
    ],
    [
      'state',
      ['sonia.k', 'cleo', 'leo', 'ines'],
      ['cleo', 'leo', 'ines', 'sonia.k'],
    ],
    [
      'method',
      ['sonia.k', 'leo', 'ines', 'cleo'],
      ['cleo', 'ines', 'sonia.k', 'leo'],
    ],
    [
      'created',
      ['cleo', 'sonia.k', 'leo', 'ines'],
      ['ines', 'leo', 'sonia.k', 'cleo'],
    ],
  ] as const) {
    lookup.sortBy(key)
    assert.deepEqual(emails(lookup), first, key)
    lookup.sortBy(key)
    assert.deepEqual(emails(lookup), second, `${key} reversed`)
    assert.equal(lookup.current.value?.email, 'cleo@exemple.fr')
  }
})

test('labels, Paris dates and the highlighted part of a match', () => {
  assert.deepEqual(adminAccountStateLabels, {
    complete: 'Complet',
    pending_email: 'E-mail à vérifier',
    pending_username: 'Pseudo à choisir',
    expired: 'Inscription expirée',
  })
  assert.equal(
    formatAdminAccountDate('2026-01-01T23:30:00Z'),
    '02/01/2026 00:30',
  )
  assert.equal(
    formatAdminAccountLongDate('2026-10-01T12:34:00Z'),
    '1 octobre 2026 à 14:34',
  )
  assert.equal(
    formatAdminAccountShortDate('2026-12-26T09:11:00Z', NOW),
    '26 déc. 10:11',
  )
  assert.equal(
    formatAdminAccountShortDate('2025-12-26T09:11:00Z', NOW),
    '26 déc. 2025',
  )
  for (const format of [formatAdminAccountDate, formatAdminAccountLongDate])
    assert.equal(format('invalid'), 'Date indisponible')
  assert.equal(formatAdminAccountShortDate('invalid', NOW), 'Date indisponible')
  assert.deepEqual(splitAdminAccountMatch('leo@exemple.fr', 'exemple'), [
    'leo@',
    'exemple',
    '.fr',
  ])
  assert.deepEqual(splitAdminAccountMatch('leo', 'x'), ['leo', '', ''])
  assert.deepEqual(splitAdminAccountMatch('leo', ''), ['leo', '', ''])
})

test('shortcuts leave the fields, the lists and the browser alone', () => {
  const press = (key: string, modifier = {}) => ({
    key,
    ctrlKey: false,
    metaKey: false,
    altKey: false,
    ...modifier,
  })
  for (const [key, shortcut] of [
    ['/', 'search'],
    ['ArrowUp', 'previous'],
    ['ArrowDown', 'next'],
    ['Escape', 'close'],
    ['a', null],
  ] as const) {
    assert.equal(readAdminAccountShortcut(press(key), 'none'), shortcut)
    assert.equal(readAdminAccountShortcut(press(key), 'control'), shortcut)
    assert.equal(readAdminAccountShortcut(press(key), 'text'), null)
    assert.equal(readAdminAccountShortcut(press(key), 'list'), null)
    for (const modifier of ['ctrlKey', 'metaKey', 'altKey'])
      assert.equal(
        readAdminAccountShortcut(press(key, { [modifier]: true }), 'none'),
        null,
      )
  }
})
