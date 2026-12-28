import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { isValidShortLinkTarget } from '../app/utils/shortLinkTarget.ts'
import {
  withoutTrackingParameters,
  withSharedLinkSource,
} from '../app/utils/visitOrigin.ts'

test('only campaign parameters leave the address', () => {
  for (const [url, cleaned] of [
    ['/film/un-film?utm_source=x&utm_medium=social', '/film/un-film'],
    [
      '/ville/lille?utm_source=ig&date=2026-12-30&fbclid=a_b&UTM_Campaign=duel#x',
      '/ville/lille?date=2026-12-30#x',
    ],
    ['/films?q=%C3%A9t%C3%A9+a&utm_source=x', '/films?q=%C3%A9t%C3%A9+a'],
    // Anything else keeps its exact spelling.
    [
      '/films?q=utm_source&&my_utm_source=x',
      '/films?q=utm_source&&my_utm_source=x',
    ],
    [
      '/verification#utm_source=x?utm_source=x',
      '/verification#utm_source=x?utm_source=x',
    ],
    ['/', '/'],
  ] as const)
    assert.equal(withoutTrackingParameters(url), cleaned)
})

test('a sharing link marks its target, and the cleaned page can be shared again', () => {
  for (const [target, marked] of [
    ['/film/un-film', '/film/un-film?utm_source=partage'],
    [
      '/film/un-film?shared_theaters=ugc-25%2Ccgr-3',
      '/film/un-film?shared_theaters=ugc-25%2Ccgr-3&utm_source=partage',
    ],
  ] as const) {
    assert.equal(withSharedLinkSource(target), marked)
    assert.equal(isValidShortLinkTarget(marked), false)
    assert.equal(withoutTrackingParameters(marked), target)
    assert.equal(isValidShortLinkTarget(target), true)
  }
})

test('the address is cleaned before the router reads it', async () => {
  const [plugin, nuxt] = await Promise.all(
    [
      '../app/plugins/visit-origin.client.ts',
      '../node_modules/nuxt/dist/index.mjs',
    ].map((path) => readFile(new URL(path, import.meta.url), 'utf8')),
  )
  const order = Number(/order: (-\d+),/u.exec(plugin ?? '')?.[1])
  // The router plugin has `enforce: 'pre'`.
  const routerOrder = Number(/"user-pre": (-\d+),/u.exec(nuxt ?? '')?.[1])
  assert.ok(order < routerOrder)
})
