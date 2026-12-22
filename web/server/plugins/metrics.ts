import { createServer } from 'node:http'
import { createWebMetrics, pageLabels } from '../utils/webMetrics'

// Served on their own port, which production Compose does not publish: the
// public port must never expose them.
export default defineNitroPlugin((nitroApp) => {
  const port = Number(useRuntimeConfig().metricsPort)
  if (!port) return

  const metrics = createWebMetrics()
  const started = new WeakMap<object, number>()

  nitroApp.hooks.hook('render:before', ({ event }) => {
    started.set(event, performance.now())
    // The route cache renders with another event but the same context.
    event.context.renderedPage = true
  })
  // A render that throws has no response here: the response counter reports it.
  nitroApp.hooks.hook('render:response', (_response, { event }) => {
    const start = started.get(event)
    const labels = pageLabels(event.path)
    if (start === undefined || !labels) return
    metrics.observeRender(labels, (performance.now() - start) / 1000)
  })
  nitroApp.hooks.hook('request', (event) => {
    const labels = pageLabels(event.path)
    // The error page renders through an internal request of its own.
    if (!labels || labels.page === 'error') return
    const { req, res } = event.node
    if (req.method !== 'GET') return
    res.once('finish', () => {
      metrics.countResponse(
        labels,
        res.statusCode,
        event.context.renderedPage ? 'render' : 'cache',
      )
    })
  })

  const server = createServer((req, res) => {
    if (req.url !== '/metrics') {
      res.writeHead(404).end()
      return
    }
    res
      .writeHead(200, { 'Content-Type': 'text/plain; version=0.0.4' })
      .end(metrics.text())
  })
  // Metrics are optional: a busy port must not stop the site.
  server.on('error', (error) => console.error('[metrics]', error.message))
  server.listen(port)
  nitroApp.hooks.hook('close', () => {
    server.close()
    server.closeAllConnections()
  })
})
