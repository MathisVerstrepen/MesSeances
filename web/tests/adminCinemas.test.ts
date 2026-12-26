import assert from 'node:assert/strict'
import test from 'node:test'
import {
  useAdminCinemaChanges,
  type AdminCinemaPhoto,
} from '../app/composables/useAdminCinemaChanges.ts'
import { useAdminCinemas } from '../app/composables/useAdminCinemas.ts'
import type {
  AdminTheater,
  AdminTheaterImageResult,
  AdminTheatersResponse,
} from '../app/types/api.ts'
import {
  cinemaFileMatcher,
  cinemaPhotoFileError,
  fileSearch,
  pastedLink,
  reducedPhotoSize,
  suggestCinemas,
} from '../app/utils/adminCinemaFiles.ts'
import {
  cinemaCount,
  cinemaProviderLabels,
  cinemaRouteQuery,
  inCinemaView,
  namesOnlyCinema,
  normalizeCinemaSearch,
  parseCinemaProvider,
  parseCinemaRoute,
  searchCinemas,
  sortCinemas,
  type AdminCinemaSort,
} from '../app/utils/adminCinemaFilters.ts'
import {
  focusAt,
  moveFocus,
  sameFocus,
  visibleFrame,
} from '../app/utils/adminCinemaFraming.ts'
import { adminCinemaShortcut } from '../app/utils/adminCinemaShortcuts.ts'

function cinema(
  id: string,
  name: string,
  city: string,
  values: Partial<AdminTheater> = {},
): AdminTheater {
  return {
    provider: 'scare',
    provider_theater_id: id,
    theater_id: `scare-${id}`,
    slug: id,
    name,
    city,
    address: '',
    postal_code: '',
    upcoming_showtimes: 0,
    image_revision: 0,
    image: null,
    ...values,
  }
}

const image = (width: number, revision = 1) => ({
  image_revision: revision,
  image: { url: `/image/${revision}`, width, height: 900, size_bytes: 10 },
})

const DEFAULT_STATE = {
  view: 'missing',
  q: '',
  provider: '',
  sort: 'showtimes',
  descending: true,
  cinema: '',
} as const

test('route state normalizes bounded Unicode, rejects repeated or unknown values and keeps other query keys', () => {
  assert.equal(normalizeCinemaSearch('  Lille\n\u0000\u0085\ud800  '), 'Lille')
  assert.equal(
    Array.from(normalizeCinemaSearch('🎬'.repeat(1025))).length,
    1024,
  )
  assert.deepEqual(parseCinemaRoute({}), DEFAULT_STATE)
  const state = parseCinemaRoute({
    view: 'small',
    q: '  Lille  ',
    provider: 'ugc',
    sort: 'name',
    cinema: 'ugc-42',
  })
  assert.deepEqual(state, {
    view: 'small',
    q: 'Lille',
    provider: 'ugc',
    sort: 'name',
    descending: false,
    cinema: 'ugc-42',
  })
  // A link to a page of the former list keeps its filters.
  assert.deepEqual(
    cinemaRouteQuery(state, { keep: ['one', 'two'], q: 'old', page: '3' }),
    {
      keep: ['one', 'two'],
      view: 'small',
      q: 'Lille',
      provider: 'ugc',
      sort: 'name',
      cinema: 'ugc-42',
    },
  )
  assert.deepEqual(
    parseCinemaRoute({
      view: ['small', 'all'],
      q: ['Lille', 'Paris'],
      provider: ['ugc', 'cgr'],
      sort: 'size',
      direction: 'up',
      cinema: '../42',
    }),
    DEFAULT_STATE,
  )
  for (const provider of ['unknown', 'toString'])
    assert.equal(parseCinemaRoute({ provider }).provider, '')
  for (const provider of Object.keys(cinemaProviderLabels))
    assert.equal(parseCinemaProvider(provider), provider)
})

test('route state survives its own URL, whatever the sort', () => {
  for (const sort of [
    'showtimes',
    'name',
    'city',
    'provider',
    'width',
  ] as const)
    for (const descending of [true, false]) {
      const state = { ...DEFAULT_STATE, sort, descending }
      assert.deepEqual(parseCinemaRoute(cinemaRouteQuery(state, {})), state)
    }
})

test('a link naming only a cinema is told apart from the address the page writes', () => {
  assert.equal(namesOnlyCinema({ cinema: 'ugc-42' }), true)
  assert.equal(namesOnlyCinema({ cinema: 'ugc-42', q: 'Lille' }), false)
  assert.equal(namesOnlyCinema({}), false)
  const written = cinemaRouteQuery({ ...DEFAULT_STATE, cinema: 'ugc-42' }, {})
  assert.equal(written.view, 'missing')
  assert.equal(namesOnlyCinema(written), false)
})

test('views follow the photo and its width', () => {
  const none = cinema('1', 'Studio', 'Tours')
  const small = cinema('2', 'Studio', 'Tours', image(1799))
  const large = cinema('3', 'Studio', 'Tours', image(1800))
  const views = (item: AdminTheater) =>
    (['missing', 'small', 'with', 'all'] as const).filter((view) =>
      inCinemaView(item, view),
    )
  assert.deepEqual(views(none), ['missing', 'all'])
  assert.deepEqual(views(small), ['small', 'with', 'all'])
  assert.deepEqual(views(large), ['with', 'all'])
})

test('search ignores accents, case and word order over the name, city and postal code', () => {
  const list = [
    cinema('1', 'Le Méliès', 'Pau', { postal_code: '64000' }),
    cinema('2', 'Le Méliès', 'Montreuil', { provider: 'ugc' }),
    cinema('3', 'L’Œil', 'Pau'),
  ]
  const ids = (q: string, provider: 'ugc' | '' = '') =>
    searchCinemas(list, q, provider).map((item) => item.provider_theater_id)
  assert.deepEqual(ids(''), ['1', '2', '3'])
  assert.deepEqual(ids('pau MELIES'), ['1'])
  assert.deepEqual(ids('64000'), ['1'])
  assert.deepEqual(ids('oeil'), ['3'])
  assert.deepEqual(ids('melies', 'ugc'), ['2'])
  assert.deepEqual(ids('melies lyon'), [])
})

test('sorts are stable, numeric and readable in both directions', () => {
  const list = [
    cinema('b', 'Ciné 10', 'Pau', { upcoming_showtimes: 5, ...image(900) }),
    cinema('a', 'Ciné 2', 'Évry', { upcoming_showtimes: 5 }),
    cinema('c', 'Étoile', 'Agen', { upcoming_showtimes: 9, ...image(2000) }),
  ]
  const ids = (sort: AdminCinemaSort, descending = false) =>
    sortCinemas(list, sort, descending)
      .map((item) => item.provider_theater_id)
      .join('')
  assert.equal(ids('showtimes', true), 'cab')
  assert.equal(ids('showtimes'), 'abc')
  assert.equal(ids('name'), 'abc')
  assert.equal(ids('name', true), 'cba')
  assert.equal(ids('city'), 'cab')
  assert.equal(ids('width'), 'abc')
  assert.equal(cinemaCount(1107, 'séance'), '1\u202f107 séances')
  assert.equal(cinemaCount(1, 'séance'), '1 séance')
})

test('a file goes to the one cinema it is named after', () => {
  const match = cinemaFileMatcher([
    cinema('1', 'Cinéville Laval', 'Laval'),
    cinema('2', 'Le Rex', 'Pontivy'),
    cinema('3', 'Rex', 'Montbrison'),
    cinema('4', 'Studio 43', 'Dunkerque'),
    cinema('5', 'Utopia Bordeaux', 'Bordeaux'),
    cinema('6', 'L’Étoile', 'Lens'),
  ])
  const id = (name: string) => match(name)?.provider_theater_id
  assert.equal(id('01-cineville-laval.jpg'), '1')
  assert.equal(id('Cinéville_Laval.JPEG'), '1')
  assert.equal(id('cineville-laval-laval.webp'), '1')
  assert.equal(id('le-rex-pontivy.jpg'), '2')
  assert.equal(id('montbrison rex.png'), '3')
  assert.equal(id('scare-4.jpg'), '4')
  assert.equal(id('studio-43.jpg'), '4')
  assert.equal(id('etoile.jpg'), '6')
  // Two cinemas are called « Rex »: a missing article proves nothing.
  assert.equal(id('le-rex.jpg'), undefined)
  assert.equal(id('rex.jpg'), undefined)
  assert.equal(id('cineville.jpg'), undefined)
  assert.equal(id('IMG_2041.jpg'), undefined)
  assert.equal(id('.jpg'), undefined)
})

test('cinemas proposed for a file share the most words, then the most showtimes', () => {
  const list = [
    cinema('1', 'Rex', 'Pontivy', { upcoming_showtimes: 50 }),
    cinema('2', 'Le Grand Rex', 'Paris', { upcoming_showtimes: 10 }),
    cinema('3', 'Le Rex', 'Mamers', { upcoming_showtimes: 90 }),
    cinema('4', 'Studio', 'Tours', { upcoming_showtimes: 900 }),
  ]
  assert.equal(fileSearch('03-grand-rex.jpg'), 'grand rex')
  assert.deepEqual(
    suggestCinemas('grand rex', list).map((item) => item.provider_theater_id),
    ['2', '3', '1'],
  )
  assert.equal(suggestCinemas('grand rex', list, 1).length, 1)
  assert.deepEqual(suggestCinemas('le', list), [])
})

test('photos the API would refuse are reduced, unusable files are explained', () => {
  const mebibyte = 1024 * 1024
  assert.equal(reducedPhotoSize(4000, 3000, 5 * mebibyte), null)
  assert.deepEqual(reducedPhotoSize(4000, 3000, 5 * mebibyte + 1), {
    width: 2720,
    height: 2040,
  })
  assert.deepEqual(reducedPhotoSize(2000, 1000, 6 * mebibyte), {
    width: 2000,
    height: 1000,
  })
  assert.deepEqual(reducedPhotoSize(9000, 100, 10), { width: 2720, height: 30 })
  assert.deepEqual(reducedPhotoSize(5000, 5000, 10), {
    width: 2720,
    height: 2720,
  })
  const type = 'image/jpeg'
  assert.equal(cinemaPhotoFileError({ type, size: 20 * mebibyte }), '')
  assert.match(cinemaPhotoFileError({ type, size: 0 }), /vide/)
  assert.match(cinemaPhotoFileError({ type, size: 61 * mebibyte }), /60 Mio/)
  assert.match(cinemaPhotoFileError({ type: 'image/gif', size: 1 }), /JPEG/)
})

test('only a lone HTTPS link is taken from the clipboard', () => {
  assert.equal(pastedLink(' https://a.test/b.jpg\n'), 'https://a.test/b.jpg')
  for (const text of [
    'http://a.test/b.jpg',
    'voir https://a.test',
    'texte',
    '',
  ])
    assert.equal(pastedLink(text), '')
})

test('frames show what object-fit keeps of a photo at a point', () => {
  assert.deepEqual(visibleFrame(1.5, 3, { x: 50, y: 40 }), {
    left: 0,
    top: 20,
    width: 100,
    height: 50,
  })
  assert.deepEqual(visibleFrame(3, 1.5, { x: 100, y: 40 }), {
    left: 50,
    top: 0,
    width: 50,
    height: 100,
  })
})

test('the framing point follows the pointer inside its margins and the arrow keys', () => {
  const photo = { left: 100, top: 50, width: 232, height: 132 }
  assert.deepEqual(focusAt(116, 66, photo, 16), { x: 0, y: 0 })
  assert.deepEqual(focusAt(216, 116, photo, 16), { x: 50, y: 50 })
  assert.deepEqual(focusAt(0, 999, photo, 16), { x: 0, y: 100 })
  const point = { x: 95, y: 5 }
  assert.deepEqual(moveFocus(point, 'ArrowRight', false), { x: 96, y: 5 })
  assert.deepEqual(moveFocus(point, 'ArrowRight', true), { x: 100, y: 5 })
  assert.deepEqual(moveFocus(point, 'ArrowUp', true), { x: 95, y: 0 })
  assert.deepEqual(moveFocus(point, 'ArrowDown', false), { x: 95, y: 6 })
  assert.equal(moveFocus(point, 'Enter', false), null)
  assert.equal(sameFocus(null, undefined), true)
  assert.equal(sameFocus(point, { ...point }), true)
  assert.equal(sameFocus(point, null), false)
})

test('shortcuts leave other key combinations to the browser', () => {
  const key = (name: string, modifiers = {}) =>
    adminCinemaShortcut({
      key: name,
      ctrlKey: false,
      metaKey: false,
      altKey: false,
      shiftKey: false,
      ...modifiers,
    })
  assert.deepEqual(key('ArrowDown'), { kind: 'step', delta: 1 })
  assert.deepEqual(key('ArrowUp'), { kind: 'step', delta: -1 })
  assert.deepEqual(key('/', { shiftKey: true }), { kind: 'search' })
  assert.deepEqual(key('Enter', { ctrlKey: true }), { kind: 'save-next' })
  assert.deepEqual(key('S', { metaKey: true }), { kind: 'send-all' })
  assert.equal(key('s'), null)
  assert.equal(key('Enter'), null)
  assert.equal(key('ArrowDown', { altKey: true }), null)
  assert.equal(key('s', { ctrlKey: true, shiftKey: true }), null)
})

function response(items: AdminTheater[]): AdminTheatersResponse {
  return {
    items,
    limit: items.length,
    offset: 0,
    total: items.length,
    imports_enabled: true,
  }
}

test('inventory keeps the newest photo and only the last read', async () => {
  const waiting: ((value: AdminTheatersResponse) => void)[] = []
  const inventory = useAdminCinemas({
    load: () => new Promise((resolve) => waiting.push(resolve)),
    errorMessage: () => 'Panne',
  })
  const old = [cinema('1', 'Studio', 'Tours', image(900))]
  const first = inventory.load()
  waiting[0]!(response(old))
  assert.equal(await first, true)
  assert.equal(inventory.importsEnabled.value, true)

  // A photo saved while the list is read again is newer than the list.
  const second = inventory.load()
  inventory.apply('scare-1', image(2000, 2))
  waiting[1]!(response(old))
  await second
  assert.equal(inventory.byId.value.get('scare-1')?.image?.width, 2000)

  const late = inventory.load()
  const last = inventory.load()
  waiting[3]!(response([]))
  waiting[2]!(response(old))
  assert.deepEqual(await Promise.all([late, last]), [false, true])
  assert.equal(inventory.items.value.length, 0)
})

test('inventory keeps its cinemas after a failed read', async () => {
  let fails = false
  const inventory = useAdminCinemas({
    load: async () => {
      if (fails) throw new Error('offline')
      return response([cinema('1', 'Studio', 'Tours')])
    },
    errorMessage: () => 'Panne',
  })
  await inventory.load()
  fails = true
  assert.equal(await inventory.load(), false)
  assert.equal(inventory.error.value, 'Panne')
  assert.equal(inventory.items.value.length, 1)
  assert.equal(inventory.loading.value, false)
})

class ApiError extends Error {
  code: string
  constructor(code: string) {
    super(code)
    this.code = code
  }
}

function changesFixture() {
  const cinemas = new Map(
    [
      cinema('1', 'Studio', 'Tours'),
      cinema('2', 'Le Rex', 'Pontivy', image(900, 4)),
      cinema('3', 'Utopia', 'Bordeaux', {
        ...image(2000),
        image: { ...image(2000).image, focus: { x: 10, y: 20 } },
      }),
    ].map((item) => [item.theater_id, item]),
  )
  const released: string[] = []
  const sent: string[] = []
  const waits: number[] = []
  const failures: string[] = []
  let active = 0
  let refreshes = true
  let onRefresh = () => {}
  const store = useAdminCinemaChanges({
    find: (id) => cinemas.get(id),
    send: async (change, item, onProgress) => {
      assert.equal(++active, 1, 'one request at a time')
      onProgress(50)
      await new Promise((resolve) => setImmediate(resolve))
      active--
      sent.push(`${change.kind}:${item.theater_id}:${change.revision}`)
      const code = failures.shift()
      if (code) throw new ApiError(code)
      return {
        image_revision: item.image_revision + 1,
        image: image(2000, item.image_revision + 1).image,
      }
    },
    apply: (id, result: AdminTheaterImageResult) => {
      cinemas.set(id, { ...cinemas.get(id)!, ...result })
    },
    refresh: async () => {
      onRefresh()
      return refreshes
    },
    errorCode: (cause) => (cause instanceof ApiError ? cause.code : undefined),
    errorMessage: (cause) => (cause instanceof ApiError ? cause.code : 'autre'),
    release: ({ name }) => released.push(name),
    wait: async (milliseconds) => {
      waits.push(milliseconds)
    },
  })
  const photo = (name: string): AdminCinemaPhoto => ({
    file: new File(['x'], name),
    name,
    width: 2000,
    height: 1000,
    url: `blob:${name}`,
    thumbnail: `blob:${name}:small`,
  })
  return {
    store,
    cinemas,
    released,
    sent,
    waits,
    failures,
    photo,
    onRefresh(run: () => void, succeeds = true) {
      onRefresh = run
      refreshes = succeeds
    },
  }
}

const ids = (list: readonly { id: number }[]) => list.map(({ id }) => id)

test('photos are sent one by one and leave the list once saved', async () => {
  const f = changesFixture()
  const { store } = f
  store.addPhoto(f.photo('a'), 'scare-1')
  store.addPhoto(f.photo('b'), 'scare-2')
  store.addPhoto(f.photo('c'), null)
  store.addUnreadable('d.pdf', 'Illisible')
  assert.equal(store.changes.value.length, 4)
  assert.equal(store.sendable.value.length, 2)
  const sending = store.send(ids(store.changes.value))
  assert.deepEqual(
    store.changes.value.map(({ state }) => state),
    ['sending', 'waiting', 'ready', 'ready'],
  )
  assert.equal(store.changes.value[0]!.progress, 50)
  await sending
  assert.deepEqual(f.sent, ['photo:scare-1:0', 'photo:scare-2:4'])
  assert.deepEqual(f.released, ['a', 'b'])
  assert.deepEqual(
    store.saved.value.map(({ cinema: id }) => id),
    ['scare-1', 'scare-2'],
  )
  assert.equal(f.cinemas.get('scare-2')?.image_revision, 5)
  assert.equal(store.changes.value.length, 2)
})

test('a change queued during a send joins it', async () => {
  const f = changesFixture()
  const first = f.store.setPhoto('scare-1', f.photo('a'))!
  const sending = f.store.send([first.id])
  const second = f.store.setPhoto('scare-2', f.photo('b'))!
  assert.equal(f.store.send([second.id]), sending)
  await sending
  assert.deepEqual(f.sent, ['photo:scare-1:0', 'photo:scare-2:4'])
  assert.equal(f.store.saved.value.length, 2)
})

test('a failure keeps the file and lets the others through; sending again retries it', async () => {
  const f = changesFixture()
  f.store.setPhoto('scare-1', f.photo('a'))
  f.store.setPhoto('scare-2', f.photo('b'))
  f.failures.push('cinema_image_invalid')
  await f.store.send(ids(f.store.changes.value))
  const [failed] = f.store.changes.value
  assert.equal(f.store.changes.value.length, 1)
  assert.equal(failed?.cinema, 'scare-1')
  assert.equal(failed?.state, 'failed')
  assert.equal(failed?.error, 'cinema_image_invalid')
  assert.equal(failed?.photo?.name, 'a')
  assert.deepEqual(f.released, ['b'])
  await f.store.send([failed!.id])
  assert.equal(f.store.changes.value.length, 0)
})

test('a busy server is waited for, then reported', async () => {
  const f = changesFixture()
  const change = f.store.setPhoto('scare-1', f.photo('a'))!
  f.failures.push('cinema_image_busy', 'cinema_image_busy')
  await f.store.send([change.id])
  assert.deepEqual(f.waits, [1000, 2000])
  assert.equal(f.store.changes.value.length, 0)
  const other = f.store.setPhoto('scare-2', f.photo('b'))!
  f.failures.push(...Array.from({ length: 5 }, () => 'cinema_image_busy'))
  await f.store.send([other.id])
  assert.equal(f.store.changes.value[0]?.error, 'cinema_image_busy')
})

test('a conflict keeps the photo and never replaces the other edit by itself', async () => {
  const f = changesFixture()
  const change = f.store.setPhoto('scare-2', f.photo('a'))!
  f.failures.push('cinema_image_conflict')
  f.onRefresh(() => {
    f.cinemas.set('scare-2', { ...f.cinemas.get('scare-2')!, ...image(800, 7) })
  })
  await f.store.send([change.id])
  assert.deepEqual(f.sent, ['photo:scare-2:4'])
  const [kept] = f.store.changes.value
  assert.equal(kept?.state, 'failed')
  assert.match(kept?.error ?? '', /modifiée ailleurs/)
  await f.store.send([kept!.id])
  assert.equal(f.sent.at(-1), 'photo:scare-2:7')

  const again = f.store.setPhoto('scare-1', f.photo('b'))!
  f.failures.push('cinema_image_conflict')
  f.onRefresh(() => {}, false)
  await f.store.send([again.id])
  assert.match(f.store.changes.value[0]?.error ?? '', /Actualisez la liste/)
})

test('a cinema has one change; a second file of a batch waits for its own', () => {
  const f = changesFixture()
  const { store } = f
  store.setPhoto('scare-1', f.photo('a'))
  store.setPhoto('scare-1', f.photo('b'))
  assert.deepEqual(f.released, ['a'])
  const extra = store.addPhoto(f.photo('c'), 'scare-1')
  assert.equal(extra.cinema, null)
  assert.equal(store.associate(extra.id, 'scare-1'), false)
  assert.equal(store.associate(extra.id, 'scare-2'), true)
  assert.equal(store.get(extra.id)?.revision, 4)
  assert.equal(store.associate(extra.id, null), true)
  assert.equal(store.sendable.value.length, 1)
  store.clear()
  assert.equal(store.changes.value.length, 0)
  assert.deepEqual(f.released, ['a', 'b', 'c'])
})

test('a photo being sent can be neither replaced, moved nor removed', async () => {
  const f = changesFixture()
  const { store } = f
  const change = store.setPhoto('scare-2', f.photo('a'))!
  const sending = store.send([change.id])
  assert.equal(store.setPhoto('scare-2', f.photo('b')), null)
  assert.equal(store.associate(change.id, 'scare-1'), false)
  store.setFocus('scare-2', { x: 1, y: 1 })
  store.remove(change.id)
  store.clear()
  assert.equal(store.changes.value.length, 1)
  assert.equal(store.changes.value[0]?.focus, null)
  await sending
  assert.equal(store.changes.value.length, 0)
})

test('framing changes the photo to send, or the saved one until it is back to its point', () => {
  const f = changesFixture()
  const { store } = f
  store.setFocus('scare-1', { x: 1, y: 1 })
  assert.equal(store.changes.value.length, 0, 'no photo to frame')
  store.setPhoto('scare-1', f.photo('a'))
  store.setFocus('scare-1', { x: 1, y: 1 })
  assert.deepEqual(store.changes.value[0]?.focus, { x: 1, y: 1 })

  store.setFocus('scare-3', { x: 11, y: 20 })
  assert.equal(store.byCinema.value.get('scare-3')?.kind, 'focus')
  store.setFocus('scare-3', null)
  assert.equal(store.byCinema.value.get('scare-3')?.focus, null)
  store.setFocus('scare-3', { x: 10, y: 20 })
  assert.equal(store.byCinema.value.has('scare-3'), false)
})

test('leaving the page releases the photos and stops the queue', async () => {
  const f = changesFixture()
  f.store.setPhoto('scare-1', f.photo('a'))
  f.store.setPhoto('scare-2', f.photo('b'))
  const sending = f.store.send(ids(f.store.changes.value))
  f.store.dispose()
  await sending
  assert.deepEqual(f.sent, ['photo:scare-1:0'])
  assert.deepEqual(f.released, ['a', 'b'])
})
