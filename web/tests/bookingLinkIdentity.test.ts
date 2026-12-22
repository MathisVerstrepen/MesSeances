import assert from 'node:assert/strict'
import { glob, readFile } from 'node:fs/promises'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { parse, type SFCTemplateBlock } from '@vue/compiler-sfc'
import { safeBookingUrl } from '../app/utils/bookingUrl.ts'
import { ocineShowtimes, ocineTheaters } from '../e2e/data.mjs'

type TemplateRoot = NonNullable<SFCTemplateBlock['ast']>
type TemplateElement = Extract<
  TemplateRoot['children'][number],
  { tag: string }
>

const app = fileURLToPath(new URL('../app/', import.meta.url))

function bookingLinks(node: TemplateRoot | TemplateElement): TemplateElement[] {
  return node.children.flatMap((child) =>
    'tag' in child
      ? [
          ...(child.tag === 'BookingLink' ? [child] : []),
          ...bookingLinks(child),
        ]
      : [],
  )
}

function boundNames(element: TemplateElement): Set<string> {
  return new Set(
    element.props.flatMap((prop) =>
      'arg' in prop && prop.arg && 'content' in prop.arg
        ? [prop.arg.content]
        : [],
    ),
  )
}

// Ociné links are refused without their cinema, and other chains then skip the
// check that the link belongs to it.
test('every booking link names the chain, session and cinema it opens', async () => {
  const files = new Set<string>()
  for await (const file of glob('**/*.vue', { cwd: app })) {
    const { descriptor } = parse(await readFile(`${app}${file}`, 'utf8'))
    const ast = descriptor.template?.ast
    if (!ast) continue
    for (const link of bookingLinks(ast)) {
      files.add(file)
      const bound = boundNames(link)
      for (const name of ['provider', 'showtime-id', 'theater-id'])
        assert.ok(
          bound.has(name),
          `${file}:${link.loc.start.line} BookingLink lacks :${name}`,
        )
    }
  }
  for (const name of ['ShowtimeResultBox', 'ShowtimeResultLine'])
    assert.ok(files.has(`components/${name}.vue`), name)
})

test('an Ociné booking link needs its cinema', () => {
  const venue = ocineTheaters[0]!
  const showtime = ocineShowtimes(venue).showtimes[0]!
  const booking = (theaterId?: string) =>
    safeBookingUrl(showtime.booking_url, 'ocine', showtime.id, theaterId)
  assert.equal(booking(venue.id)?.url, showtime.booking_url)
  assert.equal(booking(), null)
  assert.equal(booking(ocineTheaters[1]!.id), null)
})
