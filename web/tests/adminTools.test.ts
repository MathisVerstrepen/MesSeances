import assert from 'node:assert/strict'
import { existsSync } from 'node:fs'
import test from 'node:test'
import {
  ADMIN_TOOL_GROUPS,
  ADMIN_TOOLS,
  adminToolOfDigit,
  findAdminTools,
} from '../app/utils/adminTools.ts'

const names = (search: string) => findAdminTools(search).map(({ key }) => key)

test('every tool has its page, and the groups follow each other', () => {
  for (const { path } of ADMIN_TOOLS)
    assert.ok(
      existsSync(new URL(`../app/pages${path}.vue`, import.meta.url)),
      path,
    )
  assert.deepEqual(
    [...new Set(ADMIN_TOOLS.map(({ group }) => group))],
    [...ADMIN_TOOL_GROUPS],
  )
})

test('the start of the words finds a tool, whatever case and accents', () => {
  assert.deepEqual(names('plan'), ['schedules'])
  assert.deepEqual(names('IDENTITES'), ['identities'])
  assert.deepEqual(names('meta films'), ['movies'])
  assert.deepEqual(names('cinémas'), ['sources', 'images', 'locations'])
  assert.deepEqual(names('nification'), [])
  assert.deepEqual(names('  '), [])
})

test('digits open the tools in the order of the page', () => {
  assert.equal(adminToolOfDigit('1')?.key, 'sync')
  assert.equal(adminToolOfDigit('9')?.key, 'images')
  assert.equal(adminToolOfDigit('0')?.key, 'locations')
  assert.ok(ADMIN_TOOLS.every(({ key }, i) => i < 10 || key === 'accounts'))
  for (const key of ['10', 'a', 'Enter', ''])
    assert.equal(adminToolOfDigit(key), undefined)
})
