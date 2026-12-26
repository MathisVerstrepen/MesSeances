<script setup lang="ts">
import {
  AlertTriangle,
  Check,
  ChevronDown,
  LoaderCircle,
  RefreshCw,
} from '@lucide/vue'
import type { UpcomingSyncView } from '~/utils/adminUpcomingSyncView'

// Synchronization of the releases: its state on the button, its action in the
// menu.
defineProps<{
  view: UpcomingSyncView
  disabled: boolean
  /** The list shows what the last synchronization brought. */
  listed: boolean
}>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ run: [] }>()

const root = useTemplateRef<HTMLElement>('root')
const trigger = useTemplateRef<HTMLButtonElement>('trigger')
const panelId = useId()
const icons = {
  idle: RefreshCw,
  running: LoaderCircle,
  done: Check,
  alert: AlertTriangle,
}

function onKeydown(event: KeyboardEvent) {
  if (!open.value || event.key !== 'Escape') return
  event.preventDefault()
  event.stopPropagation()
  open.value = false
  trigger.value?.focus({ preventScroll: true })
}

function onPointerDown(event: PointerEvent) {
  if (event.target instanceof Node && !root.value?.contains(event.target))
    open.value = false
}

// On the document: a pressed button is disabled, which drops its focus.
onMounted(() => {
  document.addEventListener('pointerdown', onPointerDown)
  document.addEventListener('keydown', onKeydown)
})
onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', onPointerDown)
  document.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <div ref="root" class="relative">
    <button
      ref="trigger"
      type="button"
      class="px-3 whitespace-nowrap lg:min-h-10 lg:py-1"
      :class="[
        view.tone === 'error'
          ? 'editorial-button-danger'
          : 'editorial-button-outline',
        view.tone === 'running' ? 'bg-highlight' : '',
      ]"
      :aria-expanded="open"
      :aria-controls="panelId"
      @click="open = !open"
    >
      <component
        :is="icons[view.icon]"
        :size="15"
        :class="view.icon === 'running' ? 'motion-safe:animate-spin' : ''"
        aria-hidden="true"
      />
      <span class="max-sm:sr-only">{{ view.label }}</span>
      <ChevronDown :size="14" aria-hidden="true" />
    </button>
    <p class="sr-only" role="status" aria-live="polite">{{ view.title }}</p>
    <div
      v-show="open"
      :id="panelId"
      class="absolute top-full right-0 z-30 mt-2 flex min-h-[200px] w-[min(390px,calc(100vw-2rem))] flex-col border-2 border-ink bg-surface p-4 text-[13px] shadow-[6px_6px_0_#27272a]"
    >
      <div class="flex items-center justify-between gap-3">
        <span class="font-mono text-xs font-bold">TMDB · Prochainement</span>
        <NuxtLink
          to="/admin/sync-schedules"
          class="font-semibold text-accent hover:underline"
          >Planification</NuxtLink
        >
      </div>
      <p
        class="mt-3 flex items-center gap-2 text-[15px] font-bold"
        :class="
          view.tone === 'error' ||
          (view.tone === 'warning' && view.action === 'start')
            ? 'text-primary'
            : ''
        "
      >
        <component
          :is="icons[view.icon]"
          :size="15"
          class="shrink-0"
          :class="view.icon === 'running' ? 'motion-safe:animate-spin' : ''"
          aria-hidden="true"
        />
        {{ view.title }}
      </p>
      <p v-for="line in view.lines" :key="line" class="mt-1 text-zinc-600">
        {{ line }}
      </p>
      <p v-if="listed" class="mt-1 text-zinc-600">Liste actualisée</p>
      <div v-if="view.action" class="mt-auto pt-4">
        <button
          type="button"
          class="editorial-button-outline px-3 lg:min-h-10"
          :disabled="disabled"
          @click="emit('run')"
        >
          <RefreshCw
            v-if="view.action === 'start'"
            :size="14"
            aria-hidden="true"
          />
          {{ view.actionLabel }}
        </button>
      </div>
    </div>
  </div>
</template>
