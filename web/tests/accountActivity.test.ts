import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { AccountApiError } from '../app/utils/accountState.ts'
import {
  activityShowtimesTarget,
  appendActivityItems,
  groupActivityItems,
} from '../app/utils/cinemaActivity.ts'
import {
  deferred,
  feed,
  fixture,
  session,
  settle,
  snapshot,
} from './helpers/cinemaFollowsHarness.ts'

const timeline = await readFile(
  new URL('../app/components/ActivityTimeline.vue', import.meta.url),
  'utf8',
)
const skeleton = await readFile(
  new URL('../app/components/ActivityTimelineSkeleton.vue', import.meta.url),
  'utf8',
)

test('history restoration reloads all previous pages before exposing the feed', async () => {
  const f = await fixture(true, 3)
  try {
    f.admit()
    const held = deferred<ReturnType<typeof feed>>()
    f.setActivity(async (cursor) => {
      if (!cursor) return feed('0', ['100'], 'page-2')
      if (cursor === 'page-2') return feed('0', ['99'], 'page-3')
      return held.promise
    })
    await settle()
    const page = await f.mountActivity()
    assert.equal(page.loading.value, true)
    assert.equal(page.response.value, null)
    held.resolve(feed('0', ['98'], 'page-4'))
    await settle()
    assert.equal(page.loading.value, false)
    assert.deepEqual(
      page.response.value?.items.map((item) => item.event_id),
      ['100', '99', '98'],
    )
    assert.deepEqual(f.cursors, [undefined, 'page-2', 'page-3'])
    assert.equal(f.activityPages(), 3)
    await page.refresh()
    assert.equal(f.activityPages(), 1)
  } finally {
    f.stop()
  }
})

test('restoration continuation failure keeps the reachable first page and allows retry', async () => {
  const f = await fixture(true, 3)
  try {
    f.admit()
    f.setActivity(async (cursor) => {
      if (cursor) throw new AccountApiError(503)
      return feed('0', ['100'], 'page-2')
    })
    await settle()
    const page = await f.mountActivity()
    assert.equal(page.loading.value, false)
    assert.ok(page.moreError.value)
    assert.equal(page.response.value?.next_cursor, 'page-2')
    assert.equal(f.activityPages(), 1)
    f.setActivity(async () => feed('0', ['99']))
    await page.loadMore()
    assert.equal(page.response.value?.items.length, 2)
    assert.equal(f.activityPages(), 2)
  } finally {
    f.stop()
  }
})

test('navigation during replay discards late private results and never records a stale depth', async () => {
  const f = await fixture(true, 2)
  try {
    f.admit()
    const held = deferred<ReturnType<typeof feed>>()
    f.setActivity(async (cursor) =>
      cursor ? held.promise : feed('0', ['100'], 'page-2'),
    )
    await settle()
    const page = await f.mountActivity()
    f.depart()
    held.resolve(feed('0', ['99']))
    await settle()
    assert.equal(page.response.value, null)
    assert.equal(page.loading.value, false)
    assert.equal(f.activityPages(), 2)
  } finally {
    f.stop()
  }
})

test('generic activity helpers preserve attribution and server order, deduplicate only event identity', () => {
  const items = feed('1', ['100', '99']).items
  const all = appendActivityItems(items, [
    items[1]!,
    ...feed('1', ['98']).items,
  ])
  assert.deepEqual(
    all.map((item) => item.event_id),
    ['100', '99', '98'],
  )
  assert.equal(groupActivityItems(all)[0]!.items[1]!.theater.id, 'cinema-b')
  assert.match(
    activityShowtimesTarget(items[1]!, items[1]!.theater.id, '2026-10-01')!,
    /shared_theaters=cinema-b&date=2026-10-03#schedule-heading/,
  )
})

test('feed begins only after client mount; no shared, SSR, URL, storage or private payload state', async () => {
  const f = await fixture(false)
  try {
    f.admit()
    await settle()
    await f.mountActivity()
    assert.equal(f.cursors.length, 0)
    for (const name of [
      'useAccountActivity.ts',
      '../pages/compte/activite.vue',
    ]) {
      const source = await readFile(
        new URL(`../app/composables/${name}`, import.meta.url),
        'utf8',
      )
      assert.doesNotMatch(
        source,
        /useState|useAsyncData|localStorage|sessionStorage|router\.replace|router\.push/,
      )
    }
  } finally {
    f.stop()
  }
})

test('continuation serialized, ordinary failure keeps rows and cursor; retry appends by event ID', async () => {
  const f = await fixture()
  try {
    f.admit()
    f.setActivity(async () => feed('0', ['100', '99'], 'page-2'))
    await settle()
    const page = await f.mountActivity()
    const held = deferred<ReturnType<typeof feed>>()
    f.setActivity(() => held.promise)
    const pending = page.loadMore()
    await page.loadMore()
    assert.equal(f.cursors.length, 2)
    held.reject(new AccountApiError(503))
    await pending
    assert.deepEqual(
      page.response.value?.items.map((item) => item.event_id),
      ['100', '99'],
    )
    assert.equal(page.response.value?.next_cursor, 'page-2')
    assert.ok(page.moreError.value)
    f.setActivity(async () => feed('0', ['99', '98']))
    await page.loadMore()
    assert.deepEqual(
      page.response.value?.items.map((item) => item.event_id),
      ['100', '99', '98'],
    )
    assert.deepEqual(f.cursors, [undefined, 'page-2', 'page-2'])
  } finally {
    f.stop()
  }
})

test('unchanged focus check preserves all pages and cursor without a loading skeleton or notice', async () => {
  const f = await fixture()
  try {
    f.admit()
    f.setActivity(async (cursor) =>
      cursor ? feed('0', ['98'], 'page-3') : feed('0', ['100', '99'], 'page-2'),
    )
    await settle()
    const page = await f.mountActivity()
    await page.loadMore()
    const previous = page.response.value
    const held = deferred<ReturnType<typeof feed>>()
    f.setActivity(() => held.promise)
    const pending = f.account.revalidate()
    await settle()
    assert.equal(page.response.value, previous)
    assert.equal(page.loading.value, false)
    assert.equal(f.account.writesBlocked.value, true)
    // Removed events can expose older unseen rows. Neither those nor changed
    // metadata, timestamps or cursors should announce new activity.
    held.resolve({
      ...feed('0', ['99', '97'], 'fresh-page-2'),
      generated_at: '2026-10-04T08:00:00Z',
    })
    await pending
    await settle()
    assert.equal(page.response.value, previous)
    assert.equal(page.newActivityAvailable.value, false)
    assert.equal(page.response.value?.next_cursor, 'page-3')
    f.setActivity(async (cursor) => {
      assert.equal(cursor, 'page-3')
      return feed('0', ['96'])
    })
    await page.loadMore()
    assert.deepEqual(
      page.response.value?.items.map((item) => item.event_id),
      ['100', '99', '98', '96'],
    )
  } finally {
    f.stop()
  }
})

for (const initial of [[], ['9007199254740992']]) {
  test(`new event notice preserves ${initial.length ? 'existing' : 'empty'} feed until explicit refresh`, async () => {
    const f = await fixture()
    try {
      f.admit()
      f.setActivity(async () => feed('0', initial, 'old-cursor'))
      await settle()
      const page = await f.mountActivity()
      const previous = page.response.value
      f.setActivity(async () =>
        feed('0', ['9007199254740993', ...initial], 'new-cursor'),
      )
      await f.account.revalidate()
      await settle()
      assert.equal(page.newActivityAvailable.value, true)
      assert.equal(page.response.value, previous)
      await f.account.revalidate()
      await settle()
      assert.equal(page.newActivityAvailable.value, true)
      await page.refresh()
      assert.equal(page.newActivityAvailable.value, false)
      assert.equal(page.response.value?.items[0]?.event_id, '9007199254740993')
      assert.equal(page.response.value?.next_cursor, 'new-cursor')
      await f.account.revalidate()
      await settle()
      assert.equal(page.newActivityAvailable.value, false)
    } finally {
      f.stop()
    }
  })
}

test('focus during continuation cancels stale work, releases pending state and permits retry of the same cursor', async () => {
  const f = await fixture()
  try {
    f.admit()
    f.setActivity(async () => feed('0', ['100'], 'page-2'))
    await settle()
    const page = await f.mountActivity()
    const held = deferred<ReturnType<typeof feed>>()
    f.setActivity(() => held.promise)
    const pending = page.loadMore()
    f.setActivity(async () => feed('0', ['100'], 'different-cursor'))
    await f.account.revalidate()
    await settle()
    assert.equal(page.morePending.value, false)
    assert.equal(page.response.value?.next_cursor, 'page-2')
    held.resolve(feed('0', ['99'], 'stale-cursor'))
    await pending
    assert.deepEqual(
      page.response.value?.items.map((item) => item.event_id),
      ['100'],
    )
    f.setActivity(async (cursor) => {
      assert.equal(cursor, 'page-2')
      return feed('0', ['98'])
    })
    await page.loadMore()
    assert.deepEqual(
      page.response.value?.items.map((item) => item.event_id),
      ['100', '98'],
    )
  } finally {
    f.stop()
  }
})

test('temporary focus fetch failure retains the feed and retry clears the background error', async () => {
  const f = await fixture()
  try {
    f.admit()
    f.setActivity(async () => feed('0', ['100'], 'page-2'))
    await settle()
    const page = await f.mountActivity()
    const previous = page.response.value
    f.setActivity(async () => {
      throw new AccountApiError(503)
    })
    await f.account.revalidate()
    await settle()
    assert.equal(page.response.value, previous)
    assert.equal(page.loading.value, false)
    assert.equal(page.error.value, '')
    assert.ok(page.revalidationError.value)
    assert.equal(page.newActivityAvailable.value, false)
    f.setActivity(async () => feed('0', ['100']))
    await f.account.revalidate()
    await settle()
    assert.equal(page.response.value, previous)
    assert.equal(page.revalidationError.value, '')
  } finally {
    f.stop()
  }
})

for (const status of [401, 403]) {
  test(`activity focus ${status} clears retained private content`, async () => {
    const f = await fixture()
    try {
      f.admit()
      f.setActivity(async () => feed('0', ['100']))
      await settle()
      const page = await f.mountActivity()
      f.setActivity(async () => {
        throw new AccountApiError(status)
      })
      await f.account.revalidate()
      await settle()
      assert.equal(page.response.value, null)
      assert.equal(page.newActivityAvailable.value, false)
      assert.equal(f.account.status.value, 'error')
    } finally {
      f.stop()
    }
  })
}

test('409 continuation and newer known follows discard walk and request page one', async () => {
  const f = await fixture()
  try {
    f.admit()
    f.setActivity(async () => feed('0', ['100'], 'old'))
    await settle()
    const page = await f.mountActivity()
    f.setActivity(async (cursor) => {
      if (cursor) throw new AccountApiError(409, 'theater_follows_changed')
      return feed('1', ['200'], 'new')
    })
    await page.loadMore()
    assert.deepEqual(
      page.response.value?.items.map((item) => item.event_id),
      ['200'],
    )
    f.setSnapshot(snapshot('2', ['cinema-b']))
    f.setActivity(async () => feed('2', ['300']))
    await f.account.revalidate()
    await settle()
    assert.deepEqual(
      page.response.value?.items.map((item) => item.event_id),
      ['300'],
    )
    assert.equal(f.posts.length, 0)
    assert.equal(f.cursors.at(-1), undefined)
  } finally {
    f.stop()
  }
})

for (const transition of [
  'logout',
  'owner',
  'departure',
  'unmount',
  'offline',
  'pagehide',
  'expiry',
]) {
  for (const outcome of ['success', 'error']) {
    test(`late feed ${outcome} ignored after ${transition}`, async () => {
      const f = await fixture()
      try {
        f.admit()
        await settle()
        const held = deferred<ReturnType<typeof feed>>()
        f.setActivity(() => held.promise)
        const page = await f.mountActivity()
        if (transition === 'departure') f.depart()
        else if (transition === 'unmount') f.stop()
        else if (transition === 'owner') {
          f.setActivity(async () => feed('0', [], null, 'bob'))
          f.setSnapshot(snapshot('0', [], 'bob'))
          f.admit(session('bob'))
        } else f.account.clear()
        await settle()
        if (outcome === 'success') held.resolve(feed('0', ['private-old']))
        else held.reject(new AccountApiError(503))
        await settle()
        assert.equal(
          page.response.value?.items.some(
            (item) => item.event_id === 'private-old',
          ) ?? false,
          false,
        )
        assert.equal(page.error.value, '')
      } finally {
        f.stop()
      }
    })
  }
}

test('route departure unregisters page revalidation and same-route arrival resumes fresh first page', async () => {
  const f = await fixture()
  try {
    f.admit()
    f.setActivity(async () => feed('0', ['100']))
    await settle()
    const page = await f.mountActivity()
    f.depart()
    assert.equal(page.response.value, null)
    const count = f.cursors.length
    await f.account.revalidate()
    assert.equal(f.cursors.length, count)
    f.arrivals.forEach((fn) => fn())
    await settle()
    assert.equal(page.response.value?.items[0]?.event_id, '100')
  } finally {
    f.stop()
  }
})

test('page preserves empty, retry and originating-theater links without partial-history disclosure or footer actions', async () => {
  const source = await readFile(
    new URL('../app/pages/compte/activite.vue', import.meta.url),
    'utf8',
  )
  for (const text of [
    'Aucun cinéma sélectionné',
    'Choisir mes cinémas',
    'Activité masquée pour tous vos cinémas',
    'Choisir les cinémas suivis',
    '<AccountActivityTheaters />',
    'Historique en cours d’initialisation',
    'Aucune nouvelle programmation détectée.',
    'Afficher plus',
    'Réessayer',
    'ActivityTimelineSkeleton',
    'role="alert"',
    'ActivityTimeline',
  ])
    assert.ok(source.includes(text), text)
  assert.doesNotMatch(
    source,
    /<details|<summary|Historique partiel|point de départ silencieux|programmations antérieures/,
  )
  assert.match(source, /<AccountShell[^>]*hide-explore[^>]*hide-logout/)
  assert.match(source, /:date-heading-level="2"/)
  assert.match(timeline, /item.theater.id/)
  assert.match(timeline, /\?view=activity/)
  assert.match(skeleton, /motion-safe:animate-pulse/)
  assert.match(timeline, /:data-event-id="item.event_id"/)
  const admission = await readFile(
    new URL('../app/middleware/account-auth.ts', import.meta.url),
    'utf8',
  )
  assert.match(admission, /'\/compte\/activite'/)
})

test('cinema attribution stays top aligned and links its logo to the source film page', async () => {
  const source = await readFile(
    new URL('../app/pages/compte/activite.vue', import.meta.url),
    'utf8',
  )
  const publicActivity = await readFile(
    new URL('../app/components/CinemaActivity.vue', import.meta.url),
    'utf8',
  )
  assert.match(source, /<ActivityTimeline\s+v-else\s+:groups="groups"/)
  assert.match(publicActivity, /<ActivityTimeline\s+v-else\s+:groups="groups"/)
  const attribution = timeline.match(
    /<TheaterName\s+v-if="'theater' in item"[\s\S]*?\/>/,
  )?.[0]
  assert.ok(attribution)
  assert.match(
    attribution,
    /:name="theaterDisplayName\(item.theater\)"\s+:provider="item.theater.provider"/,
  )
  assert.match(
    attribution,
    /:cinema-url="`\/cinema\/\$\{item.theater.slug\}\?view=activity`"/,
  )
  assert.match(attribution, /:movie-url="item.movie_url"/)
  assert.match(attribution, /:movie-title="item.movie.title"/)
  assert.match(attribution, /\bcompact\b/)
  assert.match(attribution, /class="text-sm font-semibold leading-5/)
  assert.doesNotMatch(attribution, /\bdecorative\b/)
  assert.doesNotMatch(timeline, /<BrandLogo|providerBrands|\.webp|\.svg/)
  assert.match(
    timeline,
    /inline-block border-l-2 pl-2 align-top text-xs font-bold leading-4/,
  )
  assert.match(
    timeline,
    /item.type === 'return_to_program' \? 'border-accent text-accent' : 'border-ink text-ink'/,
  )
})

test('newer follows arriving before first page cannot leave blank stale walk', async () => {
  const f = await fixture()
  try {
    f.setSnapshot(snapshot('2', ['cinema-b']))
    f.admit()
    await settle()
    f.setActivity(async () => feed('1', ['old']))
    const page = await f.mountActivity()
    assert.equal(page.response.value, null)
    assert.equal(page.loading.value, false)
    assert.match(page.error.value, /cinémas ou leur activité ont changé/)
    f.setActivity(async () => feed('2', ['new']))
    await page.refresh()
    assert.equal(page.response.value?.items[0]?.event_id, 'new')
  } finally {
    f.stop()
  }
})

test('movie title has small heading margins while links retain compact natural heights', async () => {
  const attribution = timeline.match(
    /<TheaterName\s+v-if="'theater' in item"[\s\S]*?\/>/,
  )?.[0]
  const title = timeline.match(
    /<component\s+:is="`h\$\{dateHeadingLevel \+ 1\}`"[\s\S]*?<\/component>/,
  )?.[0]
  assert.ok(attribution)
  assert.ok(title)
  const titleLink = title.match(/<NuxtLink[\s\S]*?<\/NuxtLink\s*>/)?.[0]
  assert.ok(titleLink)
  assert.match(attribution, /\bcompact\b/)
  assert.match(
    title,
    /class="block w-fit max-w-full hover:underline underline-offset-4/,
  )
  for (const link of [attribution, titleLink])
    assert.doesNotMatch(
      link,
      /\b(?:min-h-|h-\d|py-|pt-|pb-|my-|mt-|mb-|inline-flex)/,
    )
  assert.match(
    title,
    /cinemaMovieTarget\(item.movie.slug, eventTheaterId\(item\)\)/,
  )
  assert.match(title, /'theater' in item \? 'my-1' : 'mb-1'/)
})
