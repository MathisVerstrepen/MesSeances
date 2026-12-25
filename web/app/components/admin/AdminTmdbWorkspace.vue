<script setup lang="ts">
import { ArrowLeft } from '@lucide/vue'

// Three columns from 1600 px. Under it the side column is a panel over the
// film, and under 1024 px the list, the film and the side are three screens.
defineProps<{ sideLabel: string }>()

const { detailOpen, sideOpen } = useAdminTmdbReview()
const side = useTemplateRef<HTMLElement>('side')
let trigger: HTMLElement | null = null

// Under 1024 px the side takes the place of the film: it opens at its top, and
// the film comes back where it was left.
let filmScroll = 0

watch(sideOpen, async (open) => {
  const stacked = !window.matchMedia('(min-width: 1024px)').matches
  if (stacked && open) filmScroll = window.scrollY
  if (open) {
    trigger =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null
    await nextTick()
    if (!side.value?.contains(document.activeElement))
      side.value?.focus({ preventScroll: true })
  } else {
    const restore = side.value?.contains(document.activeElement)
    await nextTick()
    if (restore && trigger?.isConnected) trigger.focus({ preventScroll: true })
  }
  if (stacked && detailOpen.value)
    window.scrollTo({ top: open ? 0 : filmScroll })
})
</script>

<template>
  <div
    class="relative max-lg:[overflow-anchor:none] lg:grid lg:min-h-0 lg:flex-1 lg:grid-cols-[340px_minmax(0,1fr)] lg:overflow-hidden min-[100rem]:grid-cols-[400px_minmax(0,1fr)_384px]"
  >
    <section
      aria-label="Liste"
      class="flex min-w-0 flex-col lg:min-h-0 lg:border-r-2 lg:border-ink"
      :class="detailOpen ? 'max-lg:hidden' : ''"
    >
      <slot name="list" />
    </section>
    <section
      aria-label="Comparaison"
      class="flex min-w-0 flex-col lg:min-h-0"
      :class="!detailOpen || sideOpen ? 'max-lg:hidden' : ''"
    >
      <slot />
    </section>
    <aside
      ref="side"
      :aria-label="sideLabel"
      tabindex="-1"
      class="min-w-0 flex-col bg-canvas outline-none min-[100rem]:flex min-[100rem]:min-h-0 min-[100rem]:border-l-2 min-[100rem]:border-ink lg:max-[99.99rem]:absolute lg:max-[99.99rem]:inset-y-0 lg:max-[99.99rem]:right-0 lg:max-[99.99rem]:z-20 lg:max-[99.99rem]:w-96 lg:max-[99.99rem]:border-l-2 lg:max-[99.99rem]:border-ink lg:max-[99.99rem]:shadow-[-8px_0_0_#27272a]"
      :class="sideOpen && detailOpen ? 'flex' : sideOpen ? 'flex max-lg:hidden' : 'hidden'"
    >
      <div
        class="flex items-center border-b-2 border-ink px-4 py-2 min-[100rem]:hidden"
      >
        <button
          type="button"
          class="editorial-button-outline px-3"
          @click="sideOpen = false"
        >
          <ArrowLeft :size="16" aria-hidden="true" />
          Fermer
          <AdminTmdbKey label="Échap" />
        </button>
      </div>
      <div class="min-h-0 lg:flex-1 lg:overflow-y-auto lg:overscroll-contain">
        <slot name="side" />
      </div>
    </aside>
  </div>
</template>
