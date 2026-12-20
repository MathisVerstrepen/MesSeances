import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { runInNewContext } from 'node:vm'
import ts from 'typescript'
import { computed, nextTick, reactive, ref } from 'vue'
import { parse } from '@vue/compiler-sfc'
import { AccountApiError } from '../app/utils/accountState.ts'
import type { SelectionChange } from '../app/utils/publicAnalytics.ts'
import {
  deferred,
  fixture,
  session,
  settle,
  snapshot,
} from './helpers/cinemaFollowsHarness.ts'

interface FollowClickEvent {
  detail: number
  currentTarget: {
    isConnected: boolean
    disabled: boolean
    getClientRects: () => number[]
    focus: () => void
  }
}

test('follow snapshot is singleton client memory, no SSR read, storage or selection write', async () => {
  const f = await fixture(false)
  try {
    f.admit()
    await settle()
    assert.equal(f.gets, 0)
    assert.equal(f.another(), f.follows)
    assert.equal(await f.follows.save(['cinema-a'], true), '')
    assert.equal(f.posts.length, 0)
    assert.ok([...f.states.keys()].every((key) => !key.includes('follow')))
    const source = await readFile(
      new URL('../app/composables/useCinemaFollows.ts', import.meta.url),
      'utf8',
    )
    assert.doesNotMatch(
      source,
      /useState|useAsyncData|localStorage|sessionStorage|saveTheaterPreferences|setFavoriteTheaterIds|toggleFavoriteTheater/,
    )
  } finally {
    f.stop()
  }
})

test('only complete enabled owners read; shared startup reads once and committed toggles serialize', async () => {
  const f = await fixture()
  try {
    for (const next of [
      { enabled: false, state: 'anonymous', account: null },
      { enabled: true, state: 'anonymous', account: null },
      { ...session(), state: 'pending_username' },
    ] as const) {
      f.admit(next)
      await settle()
      assert.equal(f.gets, 0)
    }
    f.admit()
    f.another().startSynchronization()
    await settle()
    assert.equal(f.gets, 1)
    const held = deferred<ReturnType<typeof snapshot>>()
    f.setWrite(() => held.promise)
    const save = f.follows.save(['cinema-a'], true)
    assert.equal(f.follows.ids.value.has('cinema-a'), false)
    assert.equal(f.follows.saving.value, true)
    await f.follows.save(['cinema-b'], true)
    assert.equal(f.posts.length, 1)
    held.resolve(snapshot('1', ['cinema-a']))
    await save
    assert.equal(f.follows.ids.value.has('cinema-a'), true)
    assert.deepEqual(f.messages, ['theater-follows-changed'])
    assert.deepEqual(
      { ...f.posts[0] },
      {
        expected_username: 'alice',
        expected_revision: '0',
        theater_ids: 'cinema-a',
        followed: 'true',
      },
    )
    f.setWrite(async () => snapshot('2', [], 'alice', ['cinema-a', 'cinema-b']))
    await f.follows.save(['cinema-b', 'cinema-a', 'cinema-b'], false)
    assert.equal(f.posts[1]!.theater_ids, 'cinema-a,cinema-b')
    assert.equal(f.follows.ids.value.size, 0)
    assert.deepEqual([...f.follows.hiddenIds.value], ['cinema-a', 'cinema-b'])
    // Nothing to show or hide sends nothing.
    assert.equal(await f.follows.save([], true), '')
    assert.equal(f.posts.length, 2)
  } finally {
    f.stop()
  }
})

for (const status of [0, 409, 503]) {
  test(`follow ${status} reconciles GET without replay; failed reconciliation gates until explicit recovery`, async () => {
    const f = await fixture()
    try {
      f.admit()
      await settle()
      f.setWrite(async () => {
        f.setSnapshot(snapshot('2', ['cinema-b']))
        throw new AccountApiError(
          status,
          status === 409 ? 'theater_follows_changed' : '',
        )
      })
      assert.ok(await f.follows.save(['cinema-a'], true))
      assert.equal(f.follows.ready.value, true)
      assert.deepEqual([...f.follows.ids.value], ['cinema-b'])
      assert.equal(f.posts.length, 1)
      f.setRead(async () => {
        throw new AccountApiError(503)
      })
      await f.follows.save(['cinema-a'], true)
      assert.equal(f.follows.ready.value, false)
      await f.follows.save(['cinema-a'], true)
      assert.equal(f.posts.length, 2)
      f.setRead(async () => snapshot('3', ['cinema-a']))
      await f.follows.retry()
      assert.equal(f.follows.ready.value, true)
      assert.equal(f.posts.length, 2)
    } finally {
      f.stop()
    }
  })
}

for (const transition of [
  'logout',
  'owner',
  'same-owner',
  'offline',
  'pagehide',
]) {
  test(`late follow completion fenced after ${transition}`, async () => {
    const f = await fixture()
    try {
      f.admit()
      await settle()
      const held = deferred<ReturnType<typeof snapshot>>()
      f.setWrite(() => held.promise)
      const pending = f.follows.save(['private-cinema'], true)
      if (transition === 'owner' || transition === 'same-owner') {
        f.setSnapshot(
          snapshot('0', [], transition === 'owner' ? 'bob' : 'alice'),
        )
        f.admit(session(transition === 'owner' ? 'bob' : 'alice'))
      } else f.account.clear()
      await settle()
      held.resolve(snapshot('99', ['private-cinema']))
      await pending
      assert.equal(f.follows.ids.value.has('private-cinema'), false)
      assert.deepEqual(f.messages, [])
    } finally {
      f.stop()
    }
  })
}

test('same-owner revalidation holds writes and replaces snapshot in two phases without POST', async () => {
  const f = await fixture()
  try {
    f.admit()
    await settle()
    const held = deferred<ReturnType<typeof snapshot>>()
    f.setRead(() => held.promise)
    const refresh = f.account.revalidate()
    await settle()
    assert.equal(f.follows.writesBlocked.value, true)
    await f.follows.save(['cinema-a'], true)
    assert.equal(f.posts.length, 0)
    held.resolve(snapshot('8', ['cinema-b']))
    await refresh
    assert.equal(f.follows.revision.value, '8')
    assert.equal(f.follows.writesBlocked.value, false)
  } finally {
    f.stop()
  }
})

test('a selection saved in this tab reloads the followed cinemas once', async () => {
  const f = await fixture()
  try {
    f.admit()
    await settle()
    assert.equal(f.gets, 1)
    // The first selection read is not a change.
    f.preferenceRevision.value = '3'
    await settle()
    assert.equal(f.gets, 1)
    f.setSnapshot(snapshot('5', ['cinema-a'], 'alice', ['cinema-b']))
    f.preferenceRevision.value = '4'
    await settle()
    assert.equal(f.gets, 2)
    assert.deepEqual([...f.follows.ids.value], ['cinema-a'])
    assert.deepEqual([...f.follows.hiddenIds.value], ['cinema-b'])
    // A follow write in flight is not aborted: its CAS reports the change.
    const held = deferred<ReturnType<typeof snapshot>>()
    f.setWrite(() => held.promise)
    const pending = f.follows.save(['cinema-a'], false)
    f.preferenceRevision.value = '5'
    await settle()
    assert.equal(f.gets, 2)
    held.resolve(snapshot('6', [], 'alice', ['cinema-a', 'cinema-b']))
    assert.equal(await pending, '')
  } finally {
    f.stop()
  }
})

interface SelectionButtonExports {
  toggle?: (event: FollowClickEvent) => Promise<void>
}

test('selection button measures saved changes and drops late feedback or focus', async () => {
  const source = await readFile(
    new URL('../app/components/CinemaSelectionButton.vue', import.meta.url),
    'utf8',
  )
  for (const transition of ['none', 'theater', 'unmount', 'failure']) {
    const props = reactive({ theaterId: 'cinema-a', theaterName: 'Cinéma A' })
    const saving = deferred<boolean>()
    const feedback: string[] = []
    const measured: SelectionChange[] = []
    const unmount: (() => void)[] = []
    let focuses = 0
    const exports: SelectionButtonExports = {}
    runInNewContext(
      ts.transpileModule(
        `${parse(source).descriptor.scriptSetup!.content}\nexports.toggle = toggle`,
        {
          compilerOptions: {
            module: ts.ModuleKind.CommonJS,
            target: ts.ScriptTarget.ES2022,
          },
        },
      ).outputText,
      {
        exports,
        computed,
        nextTick,
        defineProps: () => props,
        defineEmits: () => (_event: string, message: string) =>
          feedback.push(message),
        onBeforeUnmount: (fn: () => void) => unmount.push(fn),
        document: { body: null, activeElement: null },
        useCinemaPreferences: () => ({
          isInitialized: ref(true),
          theaters: ref([{ id: 'cinema-a' }, { id: 'cinema-b' }]),
          favoriteTheaterIds: ref(['cinema-c']),
          writesBlocked: ref(false),
          isSaving: ref(false),
          toggleFavoriteTheater: () => saving.promise,
        }),
        useCinemaSelectionAnalytics: () => (change: SelectionChange) =>
          measured.push(change),
        require: () => ({}),
      },
    )
    const pending = exports.toggle!({
      detail: 0,
      currentTarget: {
        isConnected: true,
        disabled: false,
        getClientRects: () => [1],
        focus: () => focuses++,
      },
    })
    if (transition === 'theater') props.theaterId = 'cinema-b'
    else if (transition === 'unmount') unmount.forEach((fn) => fn())
    saving.resolve(transition !== 'failure')
    await pending
    if (transition === 'none') {
      assert.deepEqual(feedback, ['', ''])
      assert.equal(focuses, 1)
      assert.deepEqual(JSON.parse(JSON.stringify(measured)), [
        {
          action: 'ajout',
          moyen: 'page_cinema',
          contexte: 'cinema',
          changed: 1,
          total: 1,
        },
      ])
    } else if (transition === 'failure') {
      assert.deepEqual(feedback, [
        '',
        'La sélection n’a pas pu être enregistrée.',
      ])
      assert.deepEqual(measured, [])
    } else {
      assert.deepEqual(feedback, [''])
      assert.equal(focuses, 0)
      assert.deepEqual(measured, [])
    }
  }
  assert.match(source, /:aria-pressed="selected"/)
  assert.doesNotMatch(source, /useAccountSession|useCinemaFollows|\/connexion/)
})
