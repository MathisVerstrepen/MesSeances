import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { parse } from '@vue/compiler-sfc'

const read = (path: string) =>
  readFile(new URL(`../app/${path}`, import.meta.url), 'utf8')

test('search engines cannot use header or footer text as a page snippet', async () => {
  for (const name of ['AppHeader', 'AppFooter']) {
    const { descriptor } = parse(await read(`components/${name}.vue`))
    const root = descriptor.template?.ast?.children.find(
      (node) => 'tag' in node,
    )
    assert.ok(root && 'tag' in root, name)
    const sections = root.children.filter((node) => 'tag' in node)
    assert.ok(sections.length > 0, name)
    for (const section of sections) {
      // Google ignores data-nosnippet on any other element.
      assert.ok(['div', 'section', 'span'].includes(section.tag), name)
      assert.ok(
        section.props.some((prop) => prop.name === 'data-nosnippet'),
        `${name}: <${section.tag}> on line ${section.loc.start.line}`,
      )
    }
  }
})

test('home, film and article index descriptions name the site', async () => {
  for (const page of ['index', 'films/index', 'articles/index']) {
    const source = await read(`pages/${page}.vue`)
    const description = source.match(
      /const (?:pageDescription|description) =\s*'([^']+)'/,
    )?.[1]
    assert.ok(description, page)
    assert.match(description, /MesSeances/)
    assert.ok(description.length <= 160, page)
  }
})

test('the home page heading reads as the site name in one word', async () => {
  const { descriptor } = parse(await read('pages/index.vue'))
  const heading = descriptor.template?.content.match(/<h1[\s\S]*?<\/h1>/)?.[0]
  assert.ok(heading)
  const text = heading
    .replace(/<!--[\s\S]*?-->/g, '')
    .replace(/<br[^>]*>/g, ' ')
    .replace(/<[^>]+>/g, '')
    .trim()
  assert.equal(text, 'MesSeances')
})
