import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import {
  CONTACT_MESSAGE_MAX,
  CONTACT_MESSAGE_MIN,
  contactEmail,
  contactFailureMessage,
} from '../app/utils/contactForm.ts'

const read = (path: string) =>
  readFile(new URL(`../app/${path}`, import.meta.url), 'utf8')

test('every page footer leads to the contact page', async () => {
  assert.match(
    await read('components/AppFooter.vue'),
    /to="\/contact"[^>]*>Contact</,
  )
})

test('the contact address and limits match the legal pages and the API', async () => {
  for (const page of ['mentions-legales', 'confidentialite'])
    assert.ok(
      (await read(`pages/${page}.vue`)).includes(`mailto:${contactEmail}`),
    )
  const api = await readFile(
    new URL('../../api/internal/contact/contact.go', import.meta.url),
    'utf8',
  )
  assert.ok(api.includes(`Recipient = "${contactEmail}"`))
  assert.match(api, new RegExp(`MinMessageLength = ${CONTACT_MESSAGE_MIN}\\b`))
  assert.match(api, new RegExp(`MaxMessageLength = ${CONTACT_MESSAGE_MAX}\\b`))
})

test('contact failures say what to do next', () => {
  assert.match(contactFailureMessage(400, 'invalid_email'), /adresse e-mail/)
  assert.match(contactFailureMessage(400, 'invalid_message'), /5 000/)
  assert.match(contactFailureMessage(429, 'rate_limited'), /plus tard/)
  for (const status of [undefined, 403, 503])
    assert.ok(contactFailureMessage(status).includes(contactEmail))
})
