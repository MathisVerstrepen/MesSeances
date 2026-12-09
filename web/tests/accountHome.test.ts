import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { type Context, runInNewContext } from 'node:vm'
import test from 'node:test'
import ts from 'typescript'
import { parse } from '@vue/compiler-sfc'
import { renderToString } from '@vue/server-renderer'
import { compile, computed, createSSRApp, ref, type Ref } from 'vue'
import * as accountState from '../app/utils/accountState.ts'
import * as notificationUtils from '../app/utils/notifications.ts'
import * as accountHome from '../app/utils/accountHome.ts'
import type { AccountSession } from '../app/types/account.ts'
import type { PlanningItem } from '../app/types/planning.ts'

const read = (path: string) => readFile(new URL(path, import.meta.url), 'utf8')
const home = await read('../app/pages/compte/index.vue')
const navigation = await read('../app/components/AccountAreaNavigation.vue')
const shell = await read('../app/components/AccountShell.vue')
const settings = await read('../app/pages/compte/parametres.vue')
const middleware = await read('../app/middleware/account-auth.ts')

type Guard = (to: {
  path: string
  query: Record<string, string>
}) => Promise<string | undefined>
interface ScriptExports {
  state?: {
    account: { session: Ref<AccountSession | null> }
    complete: Ref<boolean>
    hasNewActivity: Ref<boolean>
    accountDestination: typeof accountState.accountDestination
  }
  active?: Ref<boolean>
  default?: Guard
}

function evaluate(source: string, globals: Context) {
  const exports: ScriptExports = {}
  runInNewContext(
    ts.transpileModule(source, {
      compilerOptions: {
        module: ts.ModuleKind.CommonJS,
        target: ts.ScriptTarget.ES2022,
      },
    }).outputText,
    { exports, ...globals },
  )
  return exports
}

function planningItem(overrides: Partial<PlanningItem> = {}): PlanningItem {
  return {
    id: '1',
    showtime_id: 'ugc-showing-1',
    provider: 'ugc',
    theater_id: 'ugc-1',
    theater_provider: 'ugc',
    theater_slug: 'ugc-1',
    theater_name: 'UGC Lille',
    city: 'Lille',
    city_slug: 'lille',
    movie_slug: 'film-a',
    movie_title: 'Film A',
    movie_original_language: 'en',
    movie_runtime_minutes: 100,
    service_date: '2026-12-05',
    start_time: '2026-12-05T19:30:00Z',
    end_time: '2026-12-05T21:10:00Z',
    estimated_end_time: null,
    estimated_end_ads_minutes: null,
    language: 'VOSTFR',
    format: '2D',
    room: 'Salle 1',
    booking_url: null,
    poster_url: null,
    backdrop_url: null,
    listed: true,
    created_at: '2026-12-01T10:00:00Z',
    ...overrides,
  }
}

const NOW = Date.parse('2026-12-04T10:00:00Z')

function homeFixture() {
  const session = ref<AccountSession | null>({
    enabled: true,
    state: 'complete',
    account: {
      email: 'owner@example.test',
      username: 'owner',
      has_password: true,
      google_linked: true,
      avatar_url: null,
    },
  })
  const avatarImage = ref('')
  const avatarError = ref('')
  let avatarPath: Ref<string | null> | undefined
  const watchlistReady = ref(true)
  const watchlistItems = ref([
    {
      slug: 'a',
      title: 'Film A',
      tag_ids: [],
      added_at: '2026-12-01T10:00:00Z',
    },
    {
      slug: 'b',
      title: 'Film B',
      tag_ids: [],
      added_at: '2026-12-03T10:00:00Z',
    },
  ])
  const watchedReady = ref(true)
  const watchedItems = ref([
    { slug: 'c', title: 'Film C', watched_at: '2026-12-02T10:00:00Z' },
  ])
  const planningReady = ref(true)
  const planningError = ref('')
  const planningItems = ref<PlanningItem[]>([
    planningItem({ id: 'past', start_time: '2026-12-03T19:00:00Z' }),
    planningItem({
      id: 'far',
      movie_title: 'Film B',
      start_time: '2026-12-20T18:00:00Z',
    }),
    planningItem(),
  ])
  const clock = ref<number | null>(NOW)
  const hasNew = ref(false)
  const unreadCount = ref(3)
  const notificationStatus = ref<{ unread_count: number } | null>({
    unread_count: 3,
  })
  let ensures = 0
  let title = ''
  const { descriptor } = parse(home)
  const state = evaluate(
    `${descriptor.scriptSetup!.content}\nexports.state = { account, complete, profile, signInMethods, avatarPath, avatarImage, avatarError, avatarFailed, watchlistCount, watchlistPending, lastWatchlistTitle, watchedCount, watchedPending, lastWatchedTitle, planningReady, planningPending, nextShowtime, notificationsKnown, hasNewActivity, unreadCount, unreadBadge, accountDestination, filmCountLabel, otherShowtimesLabel, unreadLabel };`,
    {
      computed,
      require: (name: string) =>
        name === '@lucide/vue'
          ? {}
          : name === '~/utils/notifications'
            ? notificationUtils
            : name === '~/utils/accountHome'
              ? accountHome
              : accountState,
      definePageMeta: (meta: { middleware: string }) =>
        assert.equal(meta.middleware, 'account-auth'),
      useHead: (head: { title: string }) => {
        title = head.title
      },
      onMounted: (callback: () => void) => callback(),
      useAccountSession: () => ({ session }),
      useAccountAvatarPreview: (path: Ref<string | null>) => {
        avatarPath = path
        return { image: avatarImage, error: avatarError, failed: () => {} }
      },
      useWatchlist: () => ({
        ready: watchlistReady,
        items: watchlistItems,
        error: ref(''),
      }),
      useWatched: () => ({
        ready: watchedReady,
        items: watchedItems,
        error: ref(''),
      }),
      usePersonalPlanning: () => ({
        ready: planningReady,
        items: planningItems,
        error: planningError,
        ensure: () => ensures++,
      }),
      useShowtimeClock: () => clock,
      useActivityNotification: () => ({ hasNew }),
      useNotificationCenter: () => ({
        unreadCount,
        status: notificationStatus,
      }),
    },
  ).state
  assert.ok(state)
  const render = async () => {
    const app = createSSRApp({
      render: compile(descriptor.template!.content),
      setup: () => state,
    })
    app.component('AccountShell', {
      props: ['title'],
      template: '<main><h1>{{ title }}</h1><slot /></main>',
    })
    app.component('NuxtLink', {
      props: ['to', 'prefetch'],
      template: '<a :href="to"><slot /></a>',
    })
    app.component('ActivityNotificationDot', {
      template: '<span data-activity-notification />',
    })
    for (const icon of [
      'Activity',
      'Bell',
      'CalendarDays',
      'Eye',
      'WatchlistIcon',
      'Settings',
      'ChevronRight',
    ])
      app.component(icon, { template: '<svg />' })
    return renderToString(app)
  }
  return {
    session,
    avatarImage,
    avatarError,
    avatarPath: () => avatarPath?.value,
    watchlistReady,
    watchlistItems,
    watchedReady,
    watchedItems,
    planningReady,
    planningError,
    planningItems,
    clock,
    hasNew,
    unreadCount,
    notificationStatus,
    render,
    title: () => title,
    ensures: () => ensures,
  }
}

const text = (html: string) =>
  html
    .replace(/<!--[^]*?-->/g, '')
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()

test('home renders settings, watchlist, watched films and activity in sidebar order without initializing settings data or secrets', async () => {
  const f = homeFixture()
  const html = await f.render()
  assert.equal(f.title(), 'Mon compte - MesSeances')
  assert.match(html, /<h1>Mon compte<\/h1>/)
  assert.equal([...html.matchAll(/<li\b/g)].length, 6)
  assert.match(html, /href="\/compte\/activite"/)
  assert.match(html, /href="\/compte\/watchlist"/)
  assert.match(html, /href="\/compte\/parametres"/)
  const homeHrefs = [...html.matchAll(/<a\b[^>]*\bhref="([^"]+)"/g)].map(
    (match) => match[1],
  )
  assert.deepEqual(homeHrefs, [
    '/compte/parametres',
    '/compte/watchlist',
    '/compte/films-vus',
    '/compte/planning',
    '/compte/activite',
    '/compte/notifications',
  ])
  // Each link is named by its section alone: summaries sit outside it.
  assert.deepEqual(
    [...html.matchAll(/<a\b[^>]*>([^]*?)<\/a>/g)].map((match) =>
      text(match[1]!),
    ),
    [
      'Paramètres',
      'Watchlist',
      'Films vus',
      'Mon Planning',
      'Activité',
      'Notifications',
    ],
  )
  const sidebar = createSSRApp({
    render: compile(parse(navigation).descriptor.template!.content),
    setup: () => ({
      settingsActive: false,
      watchlistActive: false,
      activityActive: false,
      watchedActive: false,
      planningActive: false,
      notificationsActive: false,
      upcomingEntries: [],
      hasNewActivity: false,
      unreadCount: 0,
      unreadBadge: notificationUtils.unreadBadge,
    }),
  })
  sidebar.component('NuxtLink', {
    props: ['to', 'prefetch'],
    template: '<a :href="to"><slot /></a>',
  })
  for (const icon of [
    'Settings',
    'WatchlistIcon',
    'Activity',
    'Bell',
    'CalendarDays',
  ])
    sidebar.component(icon, { template: '<svg />' })
  const sidebarHtml = await renderToString(sidebar)
  const sidebarHrefs = [
    ...sidebarHtml.matchAll(/<a\b[^>]*\bhref="([^"]+)"/g),
  ].map((match) => match[1])
  assert.deepEqual(homeHrefs, sidebarHrefs)
  assert.match(home, /:prefetch="false"/)
  assert.match(home, /min-h-12/)
  assert.match(home, /\shide-navigation[\s>]/)
  assert.match(home, /\sbare-on-phone[\s>]/)
  assert.doesNotMatch(home, /hide-logout/)
  assert.doesNotMatch(
    home,
    /useAccount(?:Api|Details|PasswordAction|Google|Secrets)\b|<AccountAvatar\b|Amis/,
  )
  assert.doesNotMatch(html, /<input|<form|Reprendre la connexion/)
  for (const [next, destination] of [
    ['anonymous', '/connexion'],
    ['pending_email', '/verification'],
    ['pending_username', '/finaliser'],
  ] as const) {
    f.session.value = { enabled: true, state: next, account: null }
    const lost = await f.render()
    assert.doesNotMatch(lost, /Rubriques du compte|href="\/compte\/parametres"/)
    assert.match(lost, /Reprendre la connexion/)
    assert.ok(lost.includes(`href="${destination}"`))
  }
  f.session.value = null
  assert.match(await f.render(), /href="\/connexion"/)
})

test('home cards summarize identity, collections, planning, activity and notifications', async () => {
  const f = homeFixture()
  const content = text(await f.render())
  assert.equal(f.ensures(), 1)
  assert.match(
    content,
    /owner owner@example\.test Google Mot de passe Paramètres/,
  )
  assert.match(content, /Watchlist 2 films Dernier ajout : Film B/)
  assert.match(content, /Films vus 1 film Dernier vu : Film C/)
  assert.match(
    content,
    /Mon Planning Prochaine séance Demain · 20h30 Film A · UGC Lille \+1 autre séance prévue/,
  )
  assert.match(content, /Activité Les changements de programme/)
  assert.doesNotMatch(content, /Du nouveau/)
  assert.match(content, /Notifications 3 non lues/)

  f.hasNew.value = true
  f.unreadCount.value = 0
  f.notificationStatus.value = { unread_count: 0 }
  f.planningItems.value = [
    planningItem({ listed: false, movie_title: 'Film D' }),
  ]
  f.watchlistItems.value = []
  let html = await f.render()
  assert.match(html, /data-activity-notification/)
  assert.match(text(html), /Activité Du nouveau Des programmes ont changé/)
  assert.match(text(html), /Notifications Tout est lu/)
  assert.match(text(html), /Film D · UGC Lille · déprogrammée/)
  assert.doesNotMatch(text(html), /autre séance/)
  assert.match(text(html), /Watchlist 0 film Les films que vous voulez voir\./)

  f.planningItems.value = []
  assert.match(text(await f.render()), /Aucune séance prévue/)

  // Unknown states show placeholders, never zero counts or a stale planning.
  f.watchlistReady.value = false
  f.watchedReady.value = false
  f.planningReady.value = false
  f.notificationStatus.value = null
  html = await f.render()
  assert.equal([...html.matchAll(/class="hub-skeleton"/g)].length, 3)
  assert.doesNotMatch(text(html), /\d+ films?|Tout est lu|Aucune séance/)
  f.planningError.value = 'down'
  assert.match(text(await f.render()), /Planning indisponible pour le moment\./)
  f.planningError.value = ''
  f.planningReady.value = true
  f.clock.value = null
  assert.doesNotMatch(text(await f.render()), /Aucune séance prévue/)
})

test('home profile shows the session photo, keeping the initial without one', async () => {
  const f = homeFixture()
  const avatar = (html: string) =>
    /<span class="hub-avatar"[^>]*>([^]*?)<\/span>/.exec(html)![1]!
  assert.equal(f.avatarPath(), null)
  assert.equal(text(avatar(await f.render())), 'O')

  // A photo revision hides the initial while its private preview loads.
  f.session.value = {
    ...f.session.value!,
    account: {
      ...f.session.value!.account!,
      avatar_url: '/api/v1/account/avatar/3',
    },
  }
  assert.equal(f.avatarPath(), '/api/v1/account/avatar/3')
  let html = avatar(await f.render())
  assert.equal(text(html), '')
  assert.doesNotMatch(html, /<img/)

  f.avatarImage.value = 'blob:synthetic-avatar'
  html = avatar(await f.render())
  assert.match(html, /<img[^>]*src="blob:synthetic-avatar"[^>]*\salt[\s>=]/)
  assert.equal(text(html), '')

  // An unavailable photo falls back to the initial.
  f.avatarImage.value = ''
  f.avatarError.value = 'Photo indisponible.'
  html = avatar(await f.render())
  assert.doesNotMatch(html, /<img/)
  assert.equal(text(html), 'O')
})

test('account home summaries pick the latest titles and the next upcoming showtime', () => {
  assert.equal(
    accountHome.latestTitle([], () => ''),
    '',
  )
  assert.equal(
    accountHome.latestTitle(
      [
        { title: 'Old', at: '2026-01-01T00:00:00Z' },
        { title: 'Broken', at: 'not a date' },
        { title: 'New', at: '2026-02-01T00:00:00Z' },
      ],
      (item) => item.at,
    ),
    'New',
  )
  assert.equal(accountHome.nextShowtimeSummary([], NOW), null)
  assert.equal(
    accountHome.nextShowtimeSummary(
      [planningItem({ start_time: '2026-12-03T19:00:00Z' })],
      NOW,
    ),
    null,
  )
  assert.deepEqual(
    accountHome.nextShowtimeSummary(
      [planningItem({ start_time: '2026-12-04T19:00:00Z' })],
      NOW,
    ),
    {
      when: 'Aujourd’hui · 20h00',
      title: 'Film A',
      theater: 'UGC Lille',
      unlisted: false,
      others: 0,
    },
  )
  // Beyond a week, the weekday alone is ambiguous: the month is added.
  assert.equal(
    accountHome.nextShowtimeSummary(
      [planningItem({ start_time: '2027-01-20T18:00:00Z' })],
      NOW,
    )?.when,
    'mer. 20 janv. · 19h00',
  )
  assert.deepEqual(
    accountHome.signInMethodLabels({
      google_linked: false,
      has_password: true,
    }),
    ['Mot de passe'],
  )
  assert.deepEqual(
    accountHome.signInMethodLabels({
      google_linked: true,
      has_password: false,
    }),
    ['Google'],
  )
  assert.equal(accountHome.filmCountLabel(0), 'film')
  assert.equal(accountHome.filmCountLabel(2), 'films')
  assert.equal(accountHome.unreadLabel(1), 'non lue')
  assert.equal(accountHome.unreadLabel(5), 'non lues')
  assert.equal(accountHome.otherShowtimesLabel(1), '+1 autre séance prévue')
  assert.equal(accountHome.otherShowtimesLabel(3), '+3 autres séances prévues')
})

test('desktop settings selection follows exact normalized route, not account home', async () => {
  const { descriptor } = parse(navigation)
  for (const path of [
    '/compte',
    '/compte/',
    '/compte/parametres',
    '/COMPTE/PARAMETRES/',
    '/compte/confirmer-email',
  ]) {
    const exports = evaluate(
      `${descriptor.scriptSetup!.content}\nexports.active = settingsActive;`,
      {
        computed,
        useRoute: () => ({ path }),
        useActivityNotification: () => ({ hasNew: ref(false) }),
        useNotificationCenter: () => ({ unreadCount: ref(0) }),
        require: () => ({}),
      },
    )
    const active = exports.active
    assert.ok(active)
    assert.equal(active.value, path.toLowerCase().includes('/parametres'))
    const app = createSSRApp({
      render: compile(descriptor.template!.content),
      setup: () => ({
        settingsActive: active,
        watchlistActive: false,
        activityActive: false,
        notificationsActive: false,
        upcomingEntries: [],
        hasNewActivity: false,
        unreadCount: 0,
        unreadBadge: notificationUtils.unreadBadge,
      }),
    })
    app.component('NuxtLink', {
      props: ['to', 'prefetch'],
      template: '<a :href="to"><slot /></a>',
    })
    app.component('Settings', { template: '<svg />' })
    app.component('Activity', { template: '<svg />' })
    app.component('WatchlistIcon', { template: '<svg />' })
    app.component('Bell', { template: '<svg />' })
    const html = await renderToString(app)
    assert.equal(html.includes('aria-current="page"'), active.value)
    assert.match(html, /href="\/compte\/parametres"/)
  }
  assert.match(navigation, /account-area-navigation hidden[^"\n]*lg:block/)
})

test('mobile section return precedes sole heading and leaves desktop geometry intact', () => {
  assert.match(settings, /back-to-account/)
  assert.match(settings, /title: 'Paramètres - MesSeances'/)
  assert.doesNotMatch(home, /back-to-account/)
  assert.equal([...shell.matchAll(/<h1\b/g)].length, 1)
  assert.match(
    shell,
    /v-if="backToAccount"\s+to="\/compte"\s+:prefetch="false"\s+class="[^"]*min-h-12[^"]*lg:hidden"/,
  )
  const returnLinkClasses = shell
    .match(/v-if="backToAccount"[\s\S]*?class="([^"]+)"/)![1]!
    .split(/\s+/)
  for (const className of ['-mt-4', 'mb-2', 'flex', 'w-fit'])
    assert.ok(returnLinkClasses.includes(className))
  assert.match(shell, /px-4 py-8 sm:px-8 lg:px-12 lg:py-10/)
  assert.ok(shell.indexOf('v-if="backToAccount"') < shell.indexOf('<h1'))
  assert.match(shell, /aria-hidden="true">‹<\/span>\s+Mon compte/)
  assert.doesNotMatch(shell, /grid-rows-\[auto_1fr\]/)
  assert.match(shell, /lg:grid-cols-\[15rem_minmax\(0,1fr\)\]/)
  assert.match(shell, /max-w-\[60rem\]/)
  // The home drops the title and sign-out rules on phones only.
  assert.match(
    shell,
    /bareOnPhone \? 'mb-6 sm:mb-9 sm:border-b-2 sm:border-ink sm:pb-8'/,
  )
  assert.match(
    shell,
    /bareOnPhone \? 'mt-6 sm:mt-8 sm:border-t-2 sm:border-ink sm:pt-4'/,
  )
  for (const state of [
    "status === 'idle'",
    "status === 'loading'",
    "status === 'error'",
    '!session.enabled',
  ])
    assert.ok(shell.includes(state))
})

test('home and settings require complete sessions while confirmation routes stay exempt', async () => {
  for (const path of [
    '/compte',
    '/compte/',
    '/COMPTE',
    '/compte/parametres',
    '/compte/parametres/',
    '/COMPTE/PARAMETRES/',
    '/compte/confirmer-email',
    '/compte/confirmer-identite',
    '/compte/activite',
    '/COMPTE/ACTIVITE/',
  ]) {
    for (const [state, destination] of [
      ['anonymous', '/connexion'],
      ['pending_email', '/verification'],
      ['pending_username', '/finaliser'],
      ['complete', undefined],
    ] as const) {
      for (const mode of [
        'ready',
        'disabled',
        'unavailable',
        'hydrate',
        'later',
      ] as const) {
        const session = ref<AccountSession | null>(
          mode === 'unavailable'
            ? null
            : { enabled: mode !== 'disabled', state, account: null },
        )
        let checks = 0
        const exports = evaluate(
          middleware.replaceAll('import.meta.client', 'true'),
          {
            require: () => accountState,
            defineNuxtRouteMiddleware: (handler: Guard) => handler,
            useNuxtApp: () => ({ isHydrating: mode === 'hydrate' }),
            useAccountSession: () => ({
              session,
              status: ref(mode === 'unavailable' ? 'error' : 'ready'),
              revalidate: async () => {
                checks++
                if (mode === 'later')
                  session.value = {
                    enabled: true,
                    state: 'anonymous',
                    account: null,
                  }
              },
            }),
            navigateTo: (to: string) => to,
          },
        )
        const guard = exports.default
        assert.ok(guard)
        const exempt =
          path.includes('/confirmer-') ||
          mode === 'disabled' ||
          mode === 'unavailable'
        assert.equal(
          await guard({ path, query: {} }),
          exempt ? undefined : mode === 'later' ? '/connexion' : destination,
          `${path} ${state} ${mode}`,
        )
        assert.equal(checks, mode === 'hydrate' ? 0 : 1)
      }
    }
  }
})
