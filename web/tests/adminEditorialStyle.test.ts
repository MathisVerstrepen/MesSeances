import assert from 'node:assert/strict'
import { readFile, readdir } from 'node:fs/promises'
import test from 'node:test'
import { compileTemplate, parse } from '@vue/compiler-sfc'

const app = new URL('../app/', import.meta.url)

test('every admin page keeps auth, and reaches the others and the logout through the common menu', async () => {
  const read = (path: string) => readFile(new URL(path, app), 'utf8')
  const pages = await readdir(new URL('pages/admin/', app))
  for (const name of pages.filter((name) => name.endsWith('.vue'))) {
    const source = await read(`pages/admin/${name}`)
    const template = parse(source).descriptor.template!.content
    if (name === 'login.vue') {
      assert.doesNotMatch(source, /<AdminMenu\b|useAdminLogout/, name)
      continue
    }
    assert.match(
      source,
      /definePageMeta\(\{ middleware: 'admin-auth' \}\)/,
      name,
    )
    assert.equal(template.match(/<AdminMenu\b/g)?.length, 1, name)
    // One wiring: the page never talks to the logout route by itself.
    assert.doesNotMatch(source, /adminLogout/, name)
    if (name !== 'index.vue')
      assert.doesNotMatch(source, /Se déconnecter|useAdminLogout/, name)
  }

  const home = await read('pages/admin/index.vue')
  const button = [
    ...parse(home).descriptor.template!.content.matchAll(
      /<button\b[^>]*>[\s\S]*?<\/button>/g,
    ),
  ].filter(([markup]) => markup.includes('Se déconnecter'))
  assert.equal(button.length, 1)
  assert.match(button[0]![0], /@click="logout"/)
  assert.match(button[0]![0], /:disabled="loggingOut"/)
  assert.match(button[0]![0], /v-if="loggingOut"/)
  assert.match(button[0]![0], /loggingOut \? 'Déconnexion…' : 'Se déconnecter'/)
  assert.match(home, /v-if="logoutError \|\| \(error && summary\)"/)

  const menu = await read('components/admin/AdminMenuDialog.vue')
  assert.match(menu, /Se déconnecter/)
  assert.match(menu, /to="\/admin"/)

  const logout = await read('composables/useAdminLogout.ts')
  assert.match(logout, /if \(loggingOut\.value\) return/)
  assert.match(logout, /loggingOut\.value = true\s+logoutError\.value = ''/)
  assert.match(logout, /await api\.adminLogout\(\)/)
  assert.match(
    logout,
    /catch \(error\) \{\s+logoutError\.value = getFrenchAdminApiError\(error\)/,
  )
  assert.match(logout, /finally \{\s+loggingOut\.value = false/)
})

test('every admin page and component template compiles', async () => {
  const pages = await readdir(new URL('pages/admin/', app))
  const components = await readdir(new URL('components/admin/', app))
  for (const [directory, names] of [
    ['pages/admin/', pages],
    ['components/admin/', components],
  ] as const) {
    for (const name of names.filter((name) => name.endsWith('.vue'))) {
      const source = await readFile(new URL(`${directory}${name}`, app), 'utf8')
      const { descriptor, errors } = parse(source)
      assert.deepEqual(errors, [], name)
      assert.ok(descriptor.template, name)
      const template = descriptor.template.content
      assert.deepEqual(
        compileTemplate({ source: template, filename: name, id: name }).errors,
        [],
        name,
      )
      if (directory === 'pages/admin/') {
        assert.match(template, /<h1[\s>]/, name)
        if (name !== 'login.vue') {
          assert.match(
            source,
            /definePageMeta\(\{ middleware: 'admin-auth' \}\)/,
            name,
          )
        }
      }
    }
  }
})

test('admin loading and empty states reuse the public editorial state component', async () => {
  for (const name of [
    'movies',
    'accounts',
    'cinemas',
    'ratings',
    'sync',
    'sync-schedules',
    'theater-locations',
    'upcoming-movies',
  ]) {
    const source = await readFile(
      new URL(`pages/admin/${name}.vue`, app),
      'utf8',
    )
    assert.match(source, /<EditorialStatePanel/, name)
  }
  assert.match(
    await readFile(new URL('components/admin/AdminTmdbEmpty.vue', app), 'utf8'),
    /<EditorialStatePanel/,
  )
  // The movie poster list has its three states inside the film panel.
  const posters = await readFile(
    new URL('components/admin/AdminMoviePosters.vue', app),
    'utf8',
  )
  assert.match(
    posters,
    /v-if="status === 'error'"[^>]+border-primary bg-primary-soft[^>]+role="alert"/,
  )
  assert.match(
    posters,
    /v-if="status === 'loading'">\s*<li[^>]+class="skeleton/,
  )
  assert.match(posters, /role="status"\s*>\s*Aucune affiche TMDB/)
})
