<script setup lang="ts">
import { Ban, X } from '@lucide/vue'
import type { PlanningBlock, PlanningBlockDraft } from '~/types/planning'
import {
  clockMinutes,
  MINUTES_PER_DAY,
  minutesClock,
  WEEKDAY_LABELS,
} from '~/utils/personalPlanning'

const props = defineProps<{
  /** Block being edited, or the starting values of a new one. */
  block: PlanningBlock | null
  initial: PlanningBlockDraft
  saving: boolean
  error: string
}>()
const emit = defineEmits<{
  close: []
  save: [draft: PlanningBlockDraft]
  delete: []
}>()

const STEP_MINUTES = 15
const dialog = ref<HTMLDialogElement | null>(null)
const labelInput = ref<HTMLInputElement | null>(null)
const label = ref('')
const repeat = ref<'weekly' | 'once'>('weekly')
const weekdays = ref<number[]>([])
const date = ref('')
const start = ref('09:00')
const end = ref('18:00')
const confirmingDelete = ref(false)
const validation = ref('')
let trigger: HTMLElement | null = null
let bodyOverflow: string | null = null

const startOptions = Array.from(
  { length: MINUTES_PER_DAY / STEP_MINUTES },
  (_, index) => minutesClock(index * STEP_MINUTES),
)
const endOptions = Array.from(
  { length: MINUTES_PER_DAY / STEP_MINUTES },
  (_, index) => minutesClock((index + 1) * STEP_MINUTES),
)
const title = computed(() =>
  props.block ? 'Modifier le créneau' : 'Banaliser des heures',
)

// Times that are not on the 15-minute grid stay selectable when editing.
function withValue(options: string[], value: string) {
  return options.includes(value) ? options : [...options, value].sort()
}

function reset() {
  const source = props.block ?? props.initial
  label.value = source.label
  repeat.value = source.date ? 'once' : 'weekly'
  weekdays.value = [...source.weekdays]
  date.value = source.date ?? props.initial.date ?? ''
  if (!weekdays.value.length && props.initial.weekdays.length)
    weekdays.value = [...props.initial.weekdays]
  start.value = source.start
  end.value = source.end
  confirmingDelete.value = false
  validation.value = ''
}

function toggleWeekday(day: number) {
  weekdays.value = weekdays.value.includes(day)
    ? weekdays.value.filter((value) => value !== day)
    : [...weekdays.value, day].sort((a, b) => a - b)
}

function submit() {
  validation.value = ''
  if (clockMinutes(end.value) <= clockMinutes(start.value)) {
    validation.value = 'La fin doit être après le début.'
    return
  }
  if (repeat.value === 'weekly' && !weekdays.value.length) {
    validation.value = 'Choisissez au moins un jour.'
    return
  }
  if (repeat.value === 'once' && !date.value) {
    validation.value = 'Choisissez une date.'
    return
  }
  emit('save', {
    label: label.value.trim().replace(/\s+/g, ' '),
    start: start.value,
    end: end.value,
    date: repeat.value === 'once' ? date.value : null,
    weekdays: repeat.value === 'weekly' ? [...weekdays.value] : [],
  })
}

function requestDelete() {
  if (!confirmingDelete.value) {
    confirmingDelete.value = true
    return
  }
  emit('delete')
}

function close() {
  emit('close')
}

function backdrop(event: MouseEvent) {
  if (event.target !== dialog.value || !dialog.value) return
  const rect = dialog.value.getBoundingClientRect()
  if (
    event.clientX < rect.left ||
    event.clientX > rect.right ||
    event.clientY < rect.top ||
    event.clientY > rect.bottom
  )
    close()
}

function keepFocusWithin(event: KeyboardEvent) {
  if (event.key !== 'Tab' || !dialog.value) return
  const elements = [
    ...dialog.value.querySelectorAll<HTMLElement>(
      'a[href], button, input, select',
    ),
  ].filter(
    (element) =>
      !element.hasAttribute('disabled') && element.getClientRects().length > 0,
  )
  const first = elements[0]
  const last = elements.at(-1)
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault()
    last?.focus()
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault()
    first?.focus()
  }
}

onMounted(() => {
  reset()
  trigger =
    document.activeElement instanceof HTMLElement
      ? document.activeElement
      : null
  dialog.value?.showModal()
  bodyOverflow = document.body.style.overflow
  document.body.style.overflow = 'hidden'
  labelInput.value?.focus({ preventScroll: true })
})

onBeforeUnmount(() => {
  dialog.value?.close()
  if (bodyOverflow !== null) document.body.style.overflow = bodyOverflow
  if (trigger?.isConnected) trigger.focus({ preventScroll: true })
})
</script>

<template>
  <Teleport to="body">
    <dialog
      ref="dialog"
      class="fixed inset-x-0 top-auto bottom-0 m-0 mx-auto flex max-h-[calc(100dvh-1rem)] w-full max-w-lg flex-col overflow-hidden border-2 border-b-0 border-ink bg-[#f8f7f2] p-0 text-ink shadow-[0_-8px_0_#27272a] backdrop:bg-black/60 sm:top-1/2 sm:bottom-auto sm:-translate-y-1/2 sm:border-b-2 sm:shadow-[8px_8px_0_#27272a]"
      aria-labelledby="planning-block-title"
      @cancel.prevent="close"
      @click="backdrop"
      @keydown="keepFocusWithin"
    >
      <header
        class="flex shrink-0 items-center gap-2.5 border-b-2 border-ink p-4 sm:px-6"
      >
        <Ban :size="18" aria-hidden="true" />
        <h2
          id="planning-block-title"
          class="text-xl font-black tracking-[-0.035em]"
        >
          {{ title }}
        </h2>
        <button
          type="button"
          class="ml-auto inline-flex size-11 shrink-0 items-center justify-center border-2 border-ink bg-surface hover:bg-[#e8e6de] focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ink"
          aria-label="Fermer"
          @click="close"
        >
          <X :size="20" aria-hidden="true" />
        </button>
      </header>
      <form class="flex min-h-0 flex-col" novalidate @submit.prevent="submit">
        <div
          class="min-h-0 space-y-5 overflow-y-auto overscroll-contain p-4 sm:px-6"
        >
          <div>
            <label
              for="planning-block-label"
              class="block font-mono text-xs font-bold"
            >
              Libellé
            </label>
            <input
              id="planning-block-label"
              ref="labelInput"
              v-model="label"
              type="text"
              maxlength="60"
              autocomplete="off"
              placeholder="Travail"
              class="editorial-field mt-2"
            >
          </div>

          <fieldset>
            <legend class="font-mono text-xs font-bold">Répétition</legend>
            <div class="mt-2 grid grid-cols-2 gap-2">
              <label
                class="flex min-h-11 cursor-pointer items-center gap-2 border-2 border-ink bg-surface px-3 text-sm font-bold has-checked:bg-highlight has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-ink"
              >
                <input
                  v-model="repeat"
                  type="radio"
                  name="planning-block-repeat"
                  value="weekly"
                  class="size-4 accent-ink"
                >
                Chaque semaine
              </label>
              <label
                class="flex min-h-11 cursor-pointer items-center gap-2 border-2 border-ink bg-surface px-3 text-sm font-bold has-checked:bg-highlight has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-ink"
              >
                <input
                  v-model="repeat"
                  type="radio"
                  name="planning-block-repeat"
                  value="once"
                  class="size-4 accent-ink"
                >
                Une seule fois
              </label>
            </div>
          </fieldset>

          <fieldset v-if="repeat === 'weekly'">
            <legend class="font-mono text-xs font-bold">Jours</legend>
            <div class="mt-2 grid grid-cols-7 gap-1">
              <label
                v-for="day in WEEKDAY_LABELS"
                :key="day.value"
                class="flex min-h-11 cursor-pointer items-center justify-center border-2 border-ink bg-surface font-mono text-xs font-bold has-checked:bg-ink has-checked:text-white has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-ink"
              >
                <input
                  type="checkbox"
                  class="sr-only"
                  :checked="weekdays.includes(day.value)"
                  :aria-label="day.long"
                  @change="toggleWeekday(day.value)"
                >
                <span aria-hidden="true">{{ day.short }}</span>
              </label>
            </div>
          </fieldset>

          <div v-else>
            <label
              for="planning-block-date"
              class="block font-mono text-xs font-bold"
            >
              Date
            </label>
            <input
              id="planning-block-date"
              v-model="date"
              type="date"
              min="2000-01-01"
              max="2100-12-31"
              class="editorial-field mt-2"
            >
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label
                for="planning-block-start"
                class="block font-mono text-xs font-bold"
              >
                Début
              </label>
              <select
                id="planning-block-start"
                v-model="start"
                class="editorial-field mt-2"
              >
                <option
                  v-for="option in withValue(startOptions, start)"
                  :key="option"
                  :value="option"
                >
                  {{ option }}
                </option>
              </select>
            </div>
            <div>
              <label
                for="planning-block-end"
                class="block font-mono text-xs font-bold"
              >
                Fin
              </label>
              <select
                id="planning-block-end"
                v-model="end"
                class="editorial-field mt-2"
              >
                <option
                  v-for="option in withValue(endOptions, end)"
                  :key="option"
                  :value="option"
                >
                  {{ option === '24:00' ? '24:00 (minuit)' : option }}
                </option>
              </select>
            </div>
          </div>

          <p
            v-if="validation || error"
            role="alert"
            class="editorial-alert p-3 text-sm"
          >
            {{ validation || error }}
          </p>
        </div>
        <footer
          class="flex shrink-0 flex-wrap items-center gap-3 border-t-2 border-ink p-4 sm:px-6"
        >
          <button
            v-if="block"
            type="button"
            class="editorial-button-danger"
            :disabled="saving"
            @click="requestDelete"
          >
            {{ confirmingDelete ? 'Confirmer la suppression' : 'Supprimer' }}
          </button>
          <button
            type="button"
            class="editorial-button-outline ml-auto"
            @click="close"
          >
            Annuler
          </button>
          <button type="submit" class="editorial-button" :disabled="saving">
            {{ saving ? 'Enregistrement…' : 'Enregistrer' }}
          </button>
        </footer>
      </form>
    </dialog>
  </Teleport>
</template>
