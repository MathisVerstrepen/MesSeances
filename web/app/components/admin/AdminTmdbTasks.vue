<script setup lang="ts">
import { ChevronDown, DatabaseZap, LoaderCircle } from '@lucide/vue'
import type { AdminTmdbJobs } from '~/composables/useAdminTmdbJobs'

// The two long TMDB jobs, their progress and their last result.
const props = defineProps<{ jobs: AdminTmdbJobs }>()
const { queue } = useAdminTmdbReview()
const { rerun, metadata, running } = props.jobs

const open = ref(false)
const root = useTemplateRef<HTMLElement>('root')
const trigger = useTemplateRef<HTMLButtonElement>('trigger')
const panelId = useId()
/** A job would change films whose decision is being sent. */
const blocked = computed(() => running.value || queue.sending.value > 0)

const tasks = computed(() => [
  {
    key: 'rerun',
    label: rerun.running.value
      ? 'Relance en cours…'
      : 'Relancer les films non résolus',
    running: rerun.running.value,
    error: rerun.error.value,
    failed: (rerun.summary.value?.failed ?? 0) > 0,
    summary: rerun.summary.value
      ? `${rerun.summary.value.failed ? 'Relance terminée avec des erreurs' : 'Relance terminée'} : ${[
          `${rerun.summary.value.processed} traité(s)`,
          `${rerun.summary.value.matched} associé(s)`,
          `${rerun.summary.value.review_required} à vérifier`,
          `${rerun.summary.value.unmatched} sans correspondance`,
          `${rerun.summary.value.reused} réutilisé(s)`,
          `${rerun.summary.value.failed} en erreur`,
        ].join(', ')}.`
      : '',
    start: rerun.start,
  },
  {
    key: 'metadata',
    label: metadata.running.value
      ? 'Actualisation en cours…'
      : 'Actualiser toutes les métadonnées TMDB',
    running: metadata.running.value,
    error: metadata.error.value,
    failed: (metadata.summary.value?.failed ?? 0) > 0,
    summary: metadata.summary.value
      ? `${metadata.summary.value.failed ? 'Actualisation terminée avec des erreurs' : 'Actualisation terminée'} : ${[
          `${metadata.summary.value.processed} traité(s)`,
          `${metadata.summary.value.updated} mis à jour`,
          `${metadata.summary.value.unchanged} inchangé(s)`,
          `${metadata.summary.value.failed} en erreur`,
        ].join(', ')}.`
      : '',
    start: metadata.start,
  },
])
/** Shown on the closed menu: a failure must not wait for it to be opened. */
const failed = computed(() =>
  tasks.value.some((task) => task.error || task.failed),
)

function close(restoreFocus: boolean) {
  open.value = false
  if (restoreFocus) trigger.value?.focus({ preventScroll: true })
}

function onKeydown(event: KeyboardEvent) {
  if (!open.value || event.key !== 'Escape') return
  event.preventDefault()
  event.stopPropagation()
  close(true)
}

function onPointerDown(event: PointerEvent) {
  if (
    open.value &&
    event.target instanceof Node &&
    !root.value?.contains(event.target)
  )
    close(false)
}

onMounted(() => document.addEventListener('pointerdown', onPointerDown))
onBeforeUnmount(() =>
  document.removeEventListener('pointerdown', onPointerDown),
)
</script>

<template>
  <div ref="root" class="relative" @keydown="onKeydown">
    <button
      ref="trigger"
      type="button"
      class="editorial-button-outline px-3 whitespace-nowrap lg:min-h-10 lg:py-1"
      :class="open ? 'bg-highlight' : ''"
      :aria-expanded="open"
      :aria-controls="panelId"
      @click="open = !open"
    >
      <LoaderCircle
        v-if="running"
        :size="16"
        class="motion-safe:animate-spin"
        aria-hidden="true"
      />
      <DatabaseZap v-else :size="16" aria-hidden="true" />
      <span class="max-sm:sr-only">Tâches TMDB</span>
      <span
        v-if="failed && !running"
        class="size-2.5 bg-primary"
        role="img"
        aria-label="Erreur"
      />
      <ChevronDown :size="14" aria-hidden="true" />
    </button>
    <div
      v-show="open"
      :id="panelId"
      class="absolute top-full right-0 z-30 mt-2 w-[min(26rem,calc(100vw-1.5rem))] divide-y divide-zinc-300 border-2 border-ink bg-surface shadow-[6px_6px_0_#27272a] max-sm:-right-14"
    >
      <div v-for="task in tasks" :key="task.key" class="p-3.5">
        <button
          type="button"
          class="editorial-button-outline w-full"
          :disabled="blocked"
          @click="task.start()"
        >
          <LoaderCircle
            v-if="task.running"
            :size="16"
            class="motion-safe:animate-spin"
            aria-hidden="true"
          />
          {{ task.label }}
        </button>
        <p v-if="task.error" class="mt-2.5 text-sm text-primary" role="alert">
          {{ task.error }}
        </p>
        <p
          v-else-if="task.summary"
          class="mt-2.5 text-sm"
          :class="task.failed ? 'text-primary' : 'text-muted'"
          role="status"
        >
          {{ task.summary }}
        </p>
      </div>
    </div>
  </div>
</template>
