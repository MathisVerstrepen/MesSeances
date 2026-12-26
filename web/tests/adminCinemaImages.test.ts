import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { runInNewContext, type Context } from 'node:vm'
import ts from 'typescript'
import { adminLoginLocation } from '../app/utils/adminReturnPath.ts'
import * as images from '../app/utils/adminCinemaImages.ts'
import * as cinemaImage from '../app/utils/cinemaImage.ts'
import type { useMesSeancesApi } from '../app/composables/useMesSeancesApi.ts'
import type {
  AdminTheater,
  AdminTheaterImageResult,
  ImageFocus,
} from '../app/types/api.ts'

async function compile<T>(
  path: string,
  globals: Context = {},
  suffix = '',
): Promise<T> {
  const raw = await readFile(new URL(path, import.meta.url), 'utf8')
  const source = raw.includes('<script')
    ? raw.split('<script setup lang="ts">')[1]!.split('</script>')[0]!
    : raw
  const exports = {}
  runInNewContext(
    ts.transpileModule(
      source
        .replaceAll('import.meta.server', 'false')
        .replaceAll('import.meta.client', 'true') + suffix,
      {
        compilerOptions: {
          module: ts.ModuleKind.CommonJS,
          target: ts.ScriptTarget.ES2022,
        },
      },
    ).outputText,
    {
      exports,
      require: (name: string) =>
        name === './cinemaImage.ts' ? cinemaImage : {},
      Blob,
      File,
      FormData,
      URL,
      AbortController,
      AbortSignal,
      TextEncoder,
      Uint8Array,
      Error,
      ...globals,
    },
  )
  // SAFETY: each fixture selects the exports declared by its compiled source.
  return exports as T
}

const utility = images
const file = () => new File(['synthetic'], 'cinema.png', { type: 'image/png' })
const path = utility.adminCinemaImagePath('ugc', '42')
const imageResult: AdminTheaterImageResult = {
  image_revision: 1,
  image: { url: `${path}/1`, width: 800, height: 400, size_bytes: 100 },
}
const browserOrigin = 'https://messeances.fr'
const splitApiBase = 'https://api.messeances.fr'
const unsafeApiBases = [
  'https://',
  'https://[broken',
  'https://api.messeances.fr:invalid',
  'https://user:password@api.messeances.fr',
  'http://user@messeances.fr',
  'ftp://api.messeances.fr',
  'file:///api',
  'javascript:alert(1)',
  'data:text/plain,api',
  `${splitApiBase}?query=1`,
  `${splitApiBase}?`,
  `${splitApiBase}#fragment`,
  `${splitApiBase}#`,
  `${splitApiBase}/with space`,
  'https://api.\nmesseances.fr',
  'https:\\api.messeances.fr',
]

test('file validation bounds input before Blob allocation, accepts exact cap and rejects unsupported MIME', () => {
  assert.equal(utility.cinemaImageFileError(file()), '')
  assert.equal(
    utility.cinemaImageFileError(
      new File([new Uint8Array(5242880)], 'a.webp', { type: 'image/webp' }),
    ),
    '',
  )
  for (const invalid of [
    new File([], 'empty.png', { type: 'image/png' }),
    new File(['x'], 'x.svg', { type: 'image/svg+xml' }),
    new File(['x'], 'x.png', { type: 'text/html' }),
    new File(['x'], 'x.jpg'),
    new File([new Uint8Array(5242881)], 'x.jpg', { type: 'image/jpeg' }),
  ])
    assert.ok(utility.cinemaImageFileError(invalid))
})

test('URL validation requires bounded direct HTTPS source without browser fetching', () => {
  for (const valid of [
    'https://photos.example.test/a.png?size=2',
    'https://example.test:443/%20photo.webp',
  ])
    assert.equal(utility.cinemaImageURLError(valid), '')
  for (const invalid of [
    '',
    'http://example.test/a',
    'https://user:pass@example.test/a',
    'https://example.test/a#part',
    'https://127.0.0.1/a',
    'https://[::1]/a',
    'https://example.test:444/a',
    'https://localhost/a',
    'https://example.test./a',
    'https://example.test/a b',
    'https://example.test/\\a',
    `https://example.test/${'a'.repeat(2048)}`,
  ])
    assert.ok(utility.cinemaImageURLError(invalid), invalid)
})

test('preview binds canonical safe revision and provider identity to configured API origin', () => {
  const origin = 'https://messeances.fr'
  assert.equal(
    utility.cinemaImagePreviewURL('', `${path}/1`, 'ugc', '42', 1, origin),
    `${origin}${path}/1`,
  )
  assert.equal(
    utility.cinemaImagePreviewURL(origin, `${path}/1`, 'ugc', '42', 1, origin),
    `${origin}${path}/1`,
  )
  for (const unsafe of [
    `https://evil.test${path}/1`,
    `//evil.test${path}/1`,
    `${splitApiBase}${path}/1`,
    `https://user:password@api.messeances.fr${path}/1`,
    `${path}/01`,
    `${path}/1?x=1`,
    `${path}/1#x`,
    `${path}/2`,
    `${path}/%31`,
    '/api/v1/admin/theaters/pathe/42/image/1',
    '/api/v1/admin/theaters/ugc/54/image/1',
  ])
    for (const base of ['', splitApiBase])
      assert.equal(
        utility.cinemaImagePreviewURL(base, unsafe, 'ugc', '42', 1, origin),
        '',
      )
  for (const revision of [0, -1, 1.5, Number.MAX_SAFE_INTEGER + 1])
    assert.equal(
      utility.cinemaImagePreviewURL(
        '',
        `${path}/${revision}`,
        'ugc',
        '42',
        revision,
        origin,
      ),
      '',
    )
  for (const base of [splitApiBase, `${splitApiBase}/`])
    assert.equal(
      utility.cinemaImagePreviewURL(base, `${path}/1`, 'ugc', '42', 1, origin),
      `${splitApiBase}${path}/1`,
    )
  for (const base of ['', '/', origin, `${origin}/`])
    assert.equal(
      utility.cinemaImagePreviewURL(base, `${path}/1`, 'ugc', '42', 1, origin),
      `${origin}${path}/1`,
    )
  for (const base of ['/gateway', '/gateway/', 'gateway'])
    assert.equal(
      utility.cinemaImagePreviewURL(base, `${path}/1`, 'ugc', '42', 1, origin),
      `${origin}/gateway${path}/1`,
    )
  assert.equal(
    utility.cinemaImagePreviewURL(
      'http://localhost:8080',
      `${path}/1`,
      'ugc',
      '42',
      1,
      'http://localhost:3000',
    ),
    `http://localhost:8080${path}/1`,
  )
  for (const base of unsafeApiBases)
    assert.equal(
      utility.cinemaImagePreviewURL(base, `${path}/1`, 'ugc', '42', 1, origin),
      '',
      base,
    )
  assert.equal(
    utility.adminCinemaImagePath('ugc', 'a/b?x'),
    '/api/v1/admin/theaters/ugc/a%2Fb%3Fx/image',
  )
})

interface UploadEvents {
  onprogress?:
    | ((event: {
        lengthComputable: boolean
        loaded: number
        total: number
      }) => void)
    | null
  onload?: (() => void) | null
}
class FakeXHR {
  static instances: FakeXHR[] = []
  upload: UploadEvents = {}
  headers: Record<string, string> = {}
  withCredentials = false
  timeout = 0
  status = 200
  responseText = JSON.stringify(imageResult)
  responseURL = `https://messeances.fr${path}`
  onload?: (() => void) | null
  onabort?: (() => void) | null
  onerror?: (() => void) | null
  ontimeout?: (() => void) | null
  onprogress?: ((event: { loaded: number }) => void) | null
  method = ''
  target = ''
  body: FormData | null = null
  constructor() {
    FakeXHR.instances.push(this)
  }
  open(method: string, target: string) {
    this.method = method
    this.target = target
  }
  setRequestHeader(key: string, value: string) {
    this.headers[key] = value
  }
  send(body: FormData) {
    this.body = body
  }
  abort() {
    this.onabort?.()
  }
}

async function uploadFixture(focus?: ImageFocus) {
  const transport = await compile<typeof images>(
    '../app/utils/adminCinemaImages.ts',
    {
      XMLHttpRequest: FakeXHR,
      window: { location: { origin: 'https://messeances.fr' } },
    },
  )
  const controller = new AbortController()
  const progress: (number | null)[] = []
  const pending = transport.uploadAdminCinemaImage(
    '',
    'ugc',
    '42',
    file(),
    0,
    controller.signal,
    (n) => progress.push(n),
    focus,
  )
  return {
    transport,
    controller,
    progress,
    pending,
    xhr: FakeXHR.instances.at(-1)!,
  }
}

test('upload sends strict multipart identity/revision, credentials, real progress and no account CSRF or content type', async () => {
  const f = await uploadFixture()
  assert.equal(f.xhr.method, 'POST')
  assert.equal(f.xhr.target, path)
  assert.equal(f.xhr.withCredentials, true)
  assert.equal(f.xhr.timeout, 25000)
  assert.deepEqual(Object.keys(f.xhr.headers), [])
  assert.deepEqual([...f.xhr.body!.keys()], ['expected_revision', 'image'])
  assert.equal(f.xhr.body!.get('expected_revision'), '0')
  assert.ok(f.xhr.body!.get('image') instanceof File)
  f.xhr.upload.onprogress?.({ lengthComputable: true, loaded: 5, total: 10 })
  f.xhr.upload.onprogress?.({ lengthComputable: false, loaded: 7, total: 0 })
  f.xhr.upload.onprogress?.({
    lengthComputable: true,
    loaded: 999,
    total: 1000,
  })
  f.xhr.upload.onload?.()
  assert.deepEqual(f.progress, [50, null, 99, 100])
  f.xhr.onload?.()
  assert.equal((await f.pending).image_revision, 1)
  assert.equal(f.xhr.onload, null)
  assert.equal(f.xhr.upload.onprogress, null)
  const framed = await uploadFixture({ x: 0, y: 72 })
  assert.equal(framed.xhr.body!.get('focus_x'), '0')
  assert.equal(framed.xhr.body!.get('focus_y'), '72')
  framed.xhr.onload?.()
  await framed.pending
})

test('upload rejects redirected, oversized, malformed and mismatched results; sanitized errors never retain raw response', async () => {
  for (const configure of [
    (xhr: FakeXHR) => {
      xhr.responseURL = 'https://evil.test/image'
    },
    (xhr: FakeXHR) => {
      xhr.responseText = 'x'.repeat(4097)
    },
    (xhr: FakeXHR) => {
      xhr.responseText = 'not json'
    },
    (xhr: FakeXHR) => {
      xhr.responseText = JSON.stringify({ ...imageResult, image_revision: 0 })
    },
    (xhr: FakeXHR) => {
      xhr.responseText = JSON.stringify({
        ...imageResult,
        image: { ...imageResult.image, url: 'https://evil.test/image' },
      })
    },
    (xhr: FakeXHR) => {
      xhr.status = 409
      xhr.responseText =
        '{"error":{"code":"cinema_image_conflict","message":"private URL/password"}}'
    },
  ]) {
    const f = await uploadFixture()
    configure(f.xhr)
    f.xhr.onload?.()
    await assert.rejects(f.pending, (cause: unknown) => {
      assert.ok(cause instanceof f.transport.AdminCinemaImageError)
      assert.doesNotMatch(JSON.stringify(cause), /private|password|evil/)
      if (f.xhr.status === 409)
        assert.equal(cause.code, 'cinema_image_conflict')
      return true
    })
  }
})

test('upload cancellation, timeout, network error and response overrun detach all callbacks without retries', async () => {
  for (const fail of ['abort', 'timeout', 'network', 'overrun'] as const) {
    const f = await uploadFixture()
    if (fail === 'abort') f.controller.abort()
    if (fail === 'timeout') f.xhr.ontimeout?.()
    if (fail === 'network') f.xhr.onerror?.()
    if (fail === 'overrun') f.xhr.onprogress?.({ loaded: 4097 })
    await assert.rejects(f.pending, f.transport.AdminCinemaImageError)
    assert.equal(f.xhr.onload, null)
    assert.equal(f.xhr.upload.onload, null)
  }
  const f = await uploadFixture()
  f.xhr.onload?.()
  await f.pending
  const count = FakeXHR.instances.length
  const aborted = new AbortController()
  aborted.abort()
  await assert.rejects(
    f.transport.uploadAdminCinemaImage(
      '',
      'ugc',
      '42',
      file(),
      0,
      aborted.signal,
      () => {},
    ),
  )
  assert.equal(FakeXHR.instances.length, count)
})

test('client methods use fixed endpoints, credentialed abortable requests, no retry and existing 401 redirect', async () => {
  const calls: {
    url: string
    options: Omit<RequestInit, 'body'> & {
      query?: Record<string, string>
      body?: unknown
      retry?: boolean
    }
  }[] = []
  const redirects: ReturnType<typeof adminLoginLocation>[] = []
  let expired = false
  const compiled = await compile<{ useMesSeancesApi: typeof useMesSeancesApi }>(
    '../app/composables/useMesSeancesApi.ts',
    {
      require: () => ({
        ...utility,
        uploadAdminCinemaImage: async () => {
          throw { status: 401 }
        },
      }),
      useRuntimeConfig: () => ({ public: { apiBase: '' } }),
      // No public analytics: reads are not measured.
      tryUseNuxtApp: () => null,
      useRoute: () => ({
        path: '/admin/cinemas',
        fullPath: '/admin/cinemas?view=small',
      }),
      adminLoginLocation,
      navigateTo: async (url: ReturnType<typeof adminLoginLocation>) => {
        redirects.push(url)
      },
      getApiErrorStatus: (cause: { status?: number }) => cause.status,
      $fetch: async (url: string, options: RequestInit) => {
        calls.push({ url, options })
        if (expired) throw { status: 401 }
        return imageResult
      },
    },
  )
  const api = compiled.useMesSeancesApi()
  const signal = new AbortController().signal
  await api.adminTheaters(signal)
  await api.adminImportTheaterImage(
    'ugc',
    'a/b',
    { expected_revision: 1, url: 'https://example.test/photo' },
    signal,
  )
  await api.adminRemoveTheaterImage(
    'ugc',
    'a/b',
    { expected_revision: 1 },
    signal,
  )
  const framing = { expected_revision: 1, focus: { x: 30, y: 20 } }
  await api.adminSetTheaterImageFocus('ugc', 'a/b', framing, signal)
  assert.equal(calls[0]!.url, '/api/v1/admin/theaters')
  assert.equal(calls[0]!.options.query?.all, 'true')
  assert.equal(calls[1]!.url, '/api/v1/admin/theaters/ugc/a%2Fb/image/import')
  assert.equal(calls[1]!.options.method, 'POST')
  assert.equal(calls[2]!.options.method, 'DELETE')
  assert.equal(calls[3]!.url, '/api/v1/admin/theaters/ugc/a%2Fb/image/focus')
  assert.equal(calls[3]!.options.method, 'PUT')
  assert.deepEqual(calls[3]!.options.body, framing)
  for (const call of calls) {
    assert.equal(call.options.credentials, 'include')
    assert.equal(call.options.signal, signal)
    assert.equal(call.options.retry, false)
    assert.equal(call.options.cache, 'no-store')
  }
  expired = true
  await assert.rejects(api.adminTheaters(signal))
  await assert.rejects(
    api.adminUploadTheaterImage('ugc', '42', file(), 0, signal, () => {}),
  )
  const login = {
    path: '/admin/login',
    query: { redirect: '/admin/cinemas?view=small' },
  }
  assert.deepEqual(redirects, [login, login])
})

test('saved photos are read at a reduced width only when they are larger', () => {
  const cinema: AdminTheater = {
    provider: 'ugc',
    provider_theater_id: '42',
    theater_id: 'ugc-42',
    slug: 'cinema',
    name: 'Le cinéma',
    city: 'Lille',
    address: '',
    postal_code: '',
    upcoming_showtimes: 0,
    ...imageResult,
  }
  const url = (width?: 800 | 1600, item = cinema) =>
    utility.adminCinemaPhotoURL('', item, browserOrigin, width)
  assert.equal(url(), `${browserOrigin}${path}/1`)
  assert.equal(url(800), `${browserOrigin}${path}/1`)
  const large = { ...cinema, image: { ...cinema.image!, width: 1601 } }
  assert.equal(url(800, large), `${browserOrigin}${path}/1/800`)
  assert.equal(url(1600, large), `${browserOrigin}${path}/1/1600`)
  assert.equal(url(800, { ...cinema, image: null }), '')
  assert.equal(url(800, { ...large, image_revision: 2 }), '')
})

test('page and dashboard expose auth, and nothing is kept outside the page', async () => {
  const read = (file: string) =>
    readFile(new URL(`../app/${file}`, import.meta.url), 'utf8')
  assert.match(await read('utils/adminTools.ts'), /path: '\/admin\/cinemas'/)
  const page = await read('pages/admin/cinemas.vue')
  assert.match(page, /definePageMeta\(\{ middleware: 'admin-auth' \}\)/)
  assert.match(page, /beforeunload/)
  assert.match(page, /onBeforeRouteLeave/)
  for (const source of [
    page,
    await read('components/admin/AdminCinemasWorkspace.vue'),
    await read('components/admin/AdminCinemaPanel.vue'),
  ])
    assert.doesNotMatch(source, /v-html|localStorage|sessionStorage/)
})
