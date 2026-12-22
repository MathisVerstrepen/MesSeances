import assert from 'node:assert/strict'
import { test } from 'node:test'
import { createWebMetrics, pageLabels } from '../server/utils/webMetrics.ts'

test('page labels stay bounded and ignore everything but pages', () => {
  const html = (page: string) => ({ page, kind: 'html' })
  assert.deepEqual(pageLabels('/'), html('home'))
  assert.deepEqual(pageLabels('/?date=2026-12-22'), html('home'))
  assert.deepEqual(pageLabels('/film/dune-12?a=1.5'), html('film'))
  assert.deepEqual(pageLabels('/cinema/ugc-lille'), html('cinema'))
  assert.deepEqual(pageLabels('/wp-login'), html('other'))
  assert.deepEqual(pageLabels('/__nuxt_error?url=/film/x'), html('error'))
  assert.deepEqual(pageLabels('/_payload.json?_b=1'), {
    page: 'home',
    kind: 'payload',
  })
  assert.deepEqual(pageLabels('/film/dune-12/_payload.json?_b=1'), {
    page: 'film',
    kind: 'payload',
  })
  for (const url of [
    '/_nuxt/entry.js',
    '/api/v1/movies',
    '/favicon.ico',
    '/sitemap.xml',
    '/sitemaps/films.xml',
    '/film/dune-12.md',
  ])
    assert.equal(pageLabels(url), null, url)
})

test('metrics text has cumulative buckets and one series per label set', () => {
  const metrics = createWebMetrics()
  const film = { page: 'film', kind: 'html' } as const
  metrics.observeRender(film, 0.04)
  metrics.observeRender(film, 40)
  metrics.countResponse(film, 200, 'render')
  metrics.countResponse(film, 200, 'cache')
  metrics.countResponse(film, 200, 'cache')
  const lines = metrics.text().split('\n')
  const render = 'messeances_web_render_duration_seconds'
  for (const line of [
    `${render}_bucket{page="film",kind="html",le="0.025"} 0`,
    `${render}_bucket{page="film",kind="html",le="0.05"} 1`,
    `${render}_bucket{page="film",kind="html",le="30"} 1`,
    `${render}_bucket{page="film",kind="html",le="+Inf"} 2`,
    `${render}_sum{page="film",kind="html"} 40.04`,
    `${render}_count{page="film",kind="html"} 2`,
    'messeances_web_responses_total{page="film",kind="html",status="200",source="render"} 1',
    'messeances_web_responses_total{page="film",kind="html",status="200",source="cache"} 2',
  ])
    assert.ok(lines.includes(line), line)
  assert.equal(lines.at(-1), '')
})
