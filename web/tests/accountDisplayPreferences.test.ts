import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { parse } from '@vue/compiler-sfc'
import { computed, effectScope, nextTick, ref, watch, type Ref } from 'vue'
import type { useDisplayPreferences } from '../app/composables/useDisplayPreferences.ts'
import type {
  AccountDisplayPreferences,
  SaveAccountDisplayPreferences,
  SessionVisibilities,
  SessionVisibility,
} from '../app/types/account.ts'
import type { HideableSessionType } from '../app/types/api.ts'
import * as accountState from '../app/utils/accountState.ts'
import * as nonFilm from '../app/utils/nonFilm.ts'
import { executeModule } from './helpers/renderVue.ts'

const read = (path: string) =>
  readFile(new URL(`../app/${path}`, import.meta.url), 'utf8')
const composable = (
  await read('composables/useDisplayPreferences.ts')
).replaceAll('import.meta.client', 'true')
const section = parse(await read('components/AccountDisplayPreferences.vue'))
  .descriptor.scriptSetup!.content

const shown: SessionVisibilities = {
  activity: 'show',
  talk: 'show',
  stage: 'show',
  film_lecture: 'show',
  surprise: 'show',
}

function preferencesFixture(
  stored: Partial<AccountDisplayPreferences> = {},
  signedIn = true,
) {
  const status = ref('ready')
  const revision = ref(0)
  const writes: SaveAccountDisplayPreferences[] = []
  const answers: (() => Promise<void>)[] = []
  let current: AccountDisplayPreferences = {
    username: 'alice',
    hidden_non_film_categories: [],
    reduced_non_film_categories: [],
    ...stored,
  }
  const list = (value: string) =>
    value.split(',').filter(nonFilm.isHideableSessionType)
  const app = {}
  const scope = effectScope(true)
  const exports = executeModule<{
    useDisplayPreferences: typeof useDisplayPreferences
  }>(
    composable,
    {
      ref,
      computed,
      watch,
      effectScope,
      readonly: <T>(value: T) => value,
      useNuxtApp: () => app,
      useAccountSession: () => ({
        status,
        revision,
        revalidating: ref(false),
        writesBlocked: ref(false),
        errorMessage: ref(''),
        session: ref({
          enabled: true,
          state: signedIn ? 'complete' : 'anonymous',
          account: signedIn ? { username: 'alice' } : null,
        }),
        onRevalidate: () => {},
        clear: () => {},
      }),
      useAccountApi: () => ({
        displayPreferences: async () => current,
        saveDisplayPreferences: async (
          input: SaveAccountDisplayPreferences,
        ) => {
          writes.push(input)
          await answers.shift()?.()
          current = {
            username: 'alice',
            hidden_non_film_categories: list(input.hidden_non_film_categories),
            reduced_non_film_categories: list(
              input.reduced_non_film_categories,
            ),
          }
          return current
        },
      }),
    },
    {
      '~/utils/accountState': accountState,
      '~/utils/nonFilm': nonFilm,
    },
  )
  const preferences = scope.run(() => exports.useDisplayPreferences())!
  return { preferences, writes, answers, stop: () => scope.stop() }
}

interface Section {
  choices: Ref<SessionVisibilities>
  feedback: Ref<string>
  saved: Ref<boolean>
  saving: Ref<boolean>
  choose: (
    type: HideableSessionType,
    visibility: SessionVisibility,
  ) => Promise<void>
}
async function sectionFixture(stored?: Partial<AccountDisplayPreferences>) {
  const f = preferencesFixture(stored)
  await nextTick()
  const scope = effectScope(true)
  const dot = { refreshes: 0 }
  const { state } = scope.run(() =>
    executeModule<{ state: Section }>(
      `${section}\nexport const state = { choices, feedback, saved, saving, choose }`,
      {
        ref,
        computed,
        watch,
        useDisplayPreferences: () => f.preferences,
        useActivityNotification: () => ({
          refresh: () => Promise.resolve(void dot.refreshes++),
        }),
      },
      { '~/utils/nonFilm': nonFilm },
    ),
  )!
  return {
    ...f,
    state,
    dot,
    stop() {
      scope.stop()
      f.stop()
    },
  }
}
function deferred() {
  let resolve = () => {}
  let reject = (_: Error) => {}
  const promise = new Promise<void>((yes, no) => {
    resolve = yes
    reject = no
  })
  return { promise, resolve, reject }
}

test('a reduced type stays on cinema pages, a hidden one leaves every listing', async (t) => {
  const f = preferencesFixture({
    hidden_non_film_categories: ['stage'],
    reduced_non_film_categories: ['surprise'],
  })
  t.after(f.stop)
  await nextTick()
  const { preferences } = f
  const show = { non_film: { category: 'stage', kind: 'show' } } as const
  const surprise = { special_screening: 'surprise' } as const
  const lecture = { special_screening: 'film_lecture' } as const
  assert.deepEqual(preferences.visibilities.value, {
    ...shown,
    stage: 'hide',
    surprise: 'reduce',
  })
  assert.deepEqual(
    [show, surprise, lecture, {}, null].map((session) => [
      preferences.hidesOnCinemaPage(session),
      preferences.hidesElsewhere(session),
    ]),
    [
      [true, true],
      [false, true],
      [false, false],
      [false, false],
      [false, false],
    ],
  )
})

test('activities are reduced for visitors and until an account chooses to show them', async (t) => {
  const quiz = { non_film: { category: 'activity', kind: 'game' } } as const
  const talk = { non_film: { category: 'talk', kind: 'lecture' } } as const
  const visitor = preferencesFixture({}, false)
  t.after(visitor.stop)
  const account = preferencesFixture()
  t.after(account.stop)
  for (const { preferences } of [visitor, account]) {
    assert.deepEqual(preferences.visibilities.value, {
      ...shown,
      activity: 'reduce',
    })
    assert.equal(preferences.hidesOnCinemaPage(quiz), false)
    assert.equal(preferences.hidesElsewhere(quiz), true)
    assert.equal(preferences.hidesElsewhere(talk), false)
  }
  await nextTick()
  // This account stored « Afficher » for every type.
  assert.equal(account.preferences.hidesElsewhere(quiz), false)
  assert.equal(visitor.preferences.hidesElsewhere(quiz), true)
})

test('a choice is stored at once, with each type in one list at most', async (t) => {
  const f = await sectionFixture({ hidden_non_film_categories: ['activity'] })
  t.after(f.stop)
  assert.deepEqual(f.state.choices.value, { ...shown, activity: 'hide' })
  await f.state.choose('surprise', 'reduce')
  await f.state.choose('activity', 'reduce')
  assert.deepEqual(f.writes, [
    {
      expected_username: 'alice',
      hidden_non_film_categories: 'activity',
      reduced_non_film_categories: 'surprise',
    },
    {
      expected_username: 'alice',
      hidden_non_film_categories: '',
      reduced_non_film_categories: 'activity,surprise',
    },
  ])
  assert.equal(f.state.saved.value, true)
  assert.equal(f.state.feedback.value, '')
  assert.deepEqual(f.state.choices.value, {
    ...shown,
    activity: 'reduce',
    surprise: 'reduce',
  })
  // Each stored choice can change what the new activity dot announces.
  assert.equal(f.dot.refreshes, 2)
})

test('choices made during a save are sent once it ends, the last one winning', async (t) => {
  const f = await sectionFixture()
  t.after(f.stop)
  const first = deferred()
  f.answers.push(() => first.promise)
  const done = f.state.choose('talk', 'reduce')
  void f.state.choose('talk', 'hide')
  void f.state.choose('stage', 'reduce')
  assert.equal(f.writes.length, 1)
  assert.equal(f.state.choices.value.talk, 'hide')
  assert.equal(f.state.saving.value, true)
  first.resolve()
  await done
  assert.equal(f.writes.length, 2)
  assert.equal(f.writes[1]!.hidden_non_film_categories, 'talk')
  assert.equal(f.writes[1]!.reduced_non_film_categories, 'stage')
  assert.equal(f.state.saving.value, false)
  assert.equal(f.state.saved.value, true)
})

test('a refused choice returns to the stored one with a message', async (t) => {
  const f = await sectionFixture({ reduced_non_film_categories: ['talk'] })
  t.after(f.stop)
  const refused = deferred()
  f.answers.push(() => refused.promise)
  const done = f.state.choose('talk', 'hide')
  assert.equal(f.state.choices.value.talk, 'hide')
  refused.reject(new accountState.AccountApiError(503, 'unavailable'))
  await done
  assert.equal(f.state.choices.value.talk, 'reduce')
  assert.notEqual(f.state.feedback.value, '')
  assert.equal(f.state.saved.value, false)
  assert.equal(f.writes.length, 1)
})
