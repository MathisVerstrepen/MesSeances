import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import {
  organizationSameAs,
  socialProfiles,
} from '../app/utils/socialProfiles.ts'

const read = (path: string) =>
  readFile(new URL(`../app/${path}`, import.meta.url), 'utf8')

test('the organization declares every official profile and the public repository', async () => {
  assert.deepEqual(organizationSameAs, [
    'https://x.com/MesSeances',
    'https://www.facebook.com/MesSeances',
    'https://www.instagram.com/messeances/',
    'https://www.threads.com/@messeances',
    'https://github.com/MathisVerstrepen/MesSeances',
  ])
  assert.match(await read('app.vue'), /sameAs: organizationSameAs/)
})

test('the footer links every social profile with an accessible name', async () => {
  assert.ok(socialProfiles.every(({ iconPath }) => iconPath.startsWith('M')))
  const footer = await read('components/AppFooter.vue')
  assert.match(footer, /v-for="profile in socialProfiles"/)
  assert.match(footer, /:href="profile\.url"/)
  assert.match(
    footer,
    /:aria-label="`MesSeances sur \$\{profile\.name\} \(nouvel onglet\)`"/,
  )
})
