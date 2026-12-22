// Prometheus metrics of the page server. The set is small and fixed, so it is
// written by hand rather than pulling a client library into the server bundle.

const PAGE_GROUPS = new Set([
  'admin',
  'articles',
  'cinema',
  'cinemas',
  'compte',
  'film',
  'films',
  'recherche',
  'ville',
])

export type PageLabels = {
  /** Bounded name of the page, never its URL. */
  page: string
  /** Full page, or the data alone for a navigation inside the site. */
  kind: 'html' | 'payload'
}

/** Labels of a page URL; null for assets, feeds and API routes. */
export function pageLabels(url: string): PageLabels | null {
  const path = url.split('?', 1)[0] ?? ''
  if (path === '/__nuxt_error') return { page: 'error', kind: 'html' }
  const payload = path.endsWith('/_payload.json')
  const page = payload ? path.slice(0, -'_payload.json'.length) : path
  const [group = '', ...rest] = page.split('/').filter(Boolean)
  if (group === '') return { page: 'home', kind: payload ? 'payload' : 'html' }
  if (group.startsWith('_') || group === 'api' || group === 'sitemaps')
    return null
  if ((rest.at(-1) ?? group).includes('.')) return null
  return {
    page: PAGE_GROUPS.has(group) ? group : 'other',
    kind: payload ? 'payload' : 'html',
  }
}

const RENDER_BUCKETS = [
  0.01, 0.025, 0.05, 0.1, 0.2, 0.3, 0.5, 0.75, 1, 1.5, 2.5, 5, 10, 30,
]

type Histogram = { buckets: number[]; sum: number; count: number }

const labelText = (labels: Record<string, string>) =>
  Object.entries(labels)
    .map(([name, value]) => `${name}="${value}"`)
    .join(',')

export function createWebMetrics() {
  const renders = new Map<string, Histogram>()
  const responses = new Map<string, number>()

  return {
    observeRender({ page, kind }: PageLabels, seconds: number) {
      const key = labelText({ page, kind })
      let histogram = renders.get(key)
      if (!histogram) {
        histogram = { buckets: RENDER_BUCKETS.map(() => 0), sum: 0, count: 0 }
        renders.set(key, histogram)
      }
      histogram.sum += seconds
      histogram.count++
      for (const [index, limit] of RENDER_BUCKETS.entries())
        if (seconds <= limit) histogram.buckets[index]!++
    },

    countResponse(
      { page, kind }: PageLabels,
      status: number,
      source: 'render' | 'cache',
    ) {
      const key = labelText({ page, kind, status: String(status), source })
      responses.set(key, (responses.get(key) ?? 0) + 1)
    },

    text(): string {
      const lines = [
        '# HELP messeances_web_render_duration_seconds Server render duration of a page, API calls included.',
        '# TYPE messeances_web_render_duration_seconds histogram',
      ]
      for (const [labels, histogram] of renders) {
        const name = 'messeances_web_render_duration_seconds'
        for (const [index, limit] of RENDER_BUCKETS.entries())
          lines.push(
            `${name}_bucket{${labels},le="${limit}"} ${histogram.buckets[index]}`,
          )
        lines.push(
          `${name}_bucket{${labels},le="+Inf"} ${histogram.count}`,
          `${name}_sum{${labels}} ${histogram.sum}`,
          `${name}_count{${labels}} ${histogram.count}`,
        )
      }
      lines.push(
        '# HELP messeances_web_responses_total Page responses, by whether this request rendered the page.',
        '# TYPE messeances_web_responses_total counter',
      )
      for (const [labels, count] of responses)
        lines.push(`messeances_web_responses_total{${labels}} ${count}`)
      return `${lines.join('\n')}\n`
    },
  }
}
