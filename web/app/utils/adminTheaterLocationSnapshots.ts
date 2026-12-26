import type { GeographicPoint } from './theaterDistance.ts'

/** Draws one map image and gives its blob URL; null when it cannot. */
export type SnapshotDraw = (point: GeographicPoint) => Promise<string | null>

interface SnapshotRequest {
  point: GeographicPoint
  done: (image: string | null) => void
}

/** Draws the images one at a time, in the order they were asked for. */
export function createSnapshotQueue(draw: SnapshotDraw) {
  const waiting = new Map<string, SnapshotRequest>()
  const images: string[] = []
  let drawing = false
  let disposed = false

  function release() {
    for (const image of images.splice(0)) URL.revokeObjectURL(image)
  }

  async function run() {
    if (drawing) return
    drawing = true
    while (!disposed) {
      const [next] = waiting
      if (!next) break
      const [id, { point, done }] = next
      waiting.delete(id)
      const image = await draw(point).catch(() => null)
      if (image) images.push(image)
      if (!disposed) done(image)
    }
    drawing = false
    if (disposed) release()
  }

  return {
    request(id: string, point: GeographicPoint, done: SnapshotRequest['done']) {
      waiting.set(id, { point, done })
      void run()
    },
    /** The card scrolled away before its turn. */
    cancel(id: string) {
      waiting.delete(id)
    },
    dispose() {
      disposed = true
      waiting.clear()
      release()
    },
  }
}
