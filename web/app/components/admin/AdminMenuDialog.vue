<script setup lang="ts">
import { House, LogOut, Search, X } from '@lucide/vue'
import { useModalDialog } from '~/composables/useModalDialog'
import type { AdminMenuResult } from '~/utils/adminMenuSearch'
import AdminMenuResults from './AdminMenuResults.vue'
import AdminMenuTools from './AdminMenuTools.vue'

const props = defineProps<{
  anchor: HTMLElement | null
  /** Over the field that opens it, instead of under the button. */
  over: boolean
}>()
const emit = defineEmits<{ close: [] }>()

const dialog = ref<HTMLDialogElement | null>(null)
const input = useTemplateRef<HTMLInputElement>('input')
const resultsId = useId()
const { keepFocusWithin } = useModalDialog(dialog)
const { load } = useAdminSummary()
const { logout } = useAdminLogout()
const { typed, text, sections, pending, failed, retry } = useAdminMenuSearch()

const results = computed(() =>
  sections.value.flatMap((section) => section.results),
)
const selected = ref(0)
/** Enter was pressed before the answer: it opens the first result. */
let opensNext = false

const selectedResult = computed(() => results.value[selected.value] ?? null)
const optionId = (result: AdminMenuResult) => `${resultsId}-${result.key}`
const status = computed(() => {
  if (!text.value) return ''
  if (pending.value) return 'Recherche…'
  const count = results.value.length
  if (!count) return failed.value.length ? '' : 'Aucun résultat'
  return `${count} ${count > 1 ? 'résultats' : 'résultat'}`
})

async function openResult(result: AdminMenuResult) {
  emit('close')
  await navigateTo(result.actions[0].to)
}

function confirm() {
  const result = selectedResult.value
  // A page is known at once; a film or a cinema may answer an older text.
  if (result && (!pending.value || result.key.startsWith('page-')))
    void openResult(result)
  else opensNext = pending.value
}

watch(typed, () => {
  selected.value = 0
  opensNext = false
})
watch(pending, (waiting) => {
  if (waiting || !opensNext) return
  opensNext = false
  if (selectedResult.value) void openResult(selectedResult.value)
})
watch(results, (next) => {
  selected.value = Math.min(selected.value, Math.max(0, next.length - 1))
})

async function moveSelection(step: number) {
  const last = results.value.length - 1
  selected.value = Math.min(last, Math.max(0, selected.value + step))
  await nextTick()
  const result = selectedResult.value
  if (result)
    document
      .getElementById(optionId(result))
      ?.scrollIntoView({ block: 'nearest' })
}

/** Without a search, the arrows walk through the tools themselves. */
function moveThroughTools(step: number) {
  const tools = [
    ...(dialog.value?.querySelectorAll<HTMLElement>('[data-admin-tool]') ?? []),
  ]
  const index = tools.findIndex((tool) => tool === document.activeElement)
  const next = index + step
  if (next < 0) input.value?.focus()
  else tools[next]?.focus()
}

function onKeydown(event: KeyboardEvent) {
  keepFocusWithin(event)
  if (event.ctrlKey || event.metaKey || event.altKey) {
    // The browser keeps its own Ctrl+K for itself.
    if (event.key.toLowerCase() === 'k') event.preventDefault()
    return
  }
  const step = { ArrowDown: 1, ArrowUp: -1 }[event.key]
  if (step) {
    event.preventDefault()
    if (text.value) void moveSelection(step)
    else moveThroughTools(step)
  } else if (
    event.key === 'Enter' &&
    event.target === input.value &&
    !event.isComposing
  ) {
    event.preventDefault()
    if (!event.repeat) confirm()
  }
}

/** A link opened in another tab leaves the menu as it is. */
function closeAfterLink(event: MouseEvent) {
  if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return
  if (event.target instanceof Element && event.target.closest('a'))
    emit('close')
}

function leave() {
  emit('close')
  void logout()
}

const position = ref({})
function place() {
  const box = props.anchor?.getBoundingClientRect()
  if (!box) return
  const top = props.over ? box.top - 10 : box.bottom + 2
  position.value = {
    '--menu-left': `${Math.max(8, props.over ? box.left - 4 : box.left)}px`,
    // The button may have scrolled away.
    '--menu-top': `${Math.min(Math.max(8, top), window.innerHeight / 3)}px`,
  }
}

onMounted(() => {
  place()
  window.addEventListener('resize', place)
  input.value?.focus()
  void load()
})
onBeforeUnmount(() => window.removeEventListener('resize', place))
</script>

<template>
  <!-- The space around the panel holds its shadow, which a dialog would clip. -->
  <dialog
    ref="dialog"
    class="fixed m-0 max-h-none max-w-none overflow-visible bg-transparent p-0 text-ink backdrop:bg-ink/28 max-lg:inset-0 max-lg:size-full lg:top-(--menu-top) lg:left-(--menu-left) lg:w-[min(960px,calc(100vw-var(--menu-left)-24px))]"
    :style="position"
    aria-label="Menu d’administration"
    @keydown="onKeydown"
    @cancel.prevent="emit('close')"
    @click.self="emit('close')"
    @click="closeAfterLink"
  >
    <div
      class="flex max-h-dvh flex-col border-ink bg-surface max-lg:border-b-2 lg:max-h-[calc(100dvh-var(--menu-top)-16px)] lg:border-2 lg:shadow-[8px_8px_0_#27272a]"
    >
      <div
        class="flex h-14 shrink-0 items-center gap-3 border-b-2 border-ink px-4 focus-within:shadow-[inset_0_0_0_2px_var(--color-highlight)]"
      >
        <Search :size="20" class="shrink-0" aria-hidden="true" />
        <input
          ref="input"
          v-model="typed"
          type="text"
          inputmode="search"
          enterkeyhint="go"
          autocomplete="off"
          autocapitalize="off"
          spellcheck="false"
          maxlength="200"
          class="h-full min-w-0 flex-1 bg-transparent text-[17px] placeholder:text-muted focus:ring-0 focus:ring-offset-0 focus:outline-none"
          placeholder="Film, cinéma ou page"
          aria-label="Film, cinéma ou page"
          role="combobox"
          aria-autocomplete="list"
          aria-haspopup="grid"
          :aria-expanded="results.length > 0"
          :aria-controls="resultsId"
          :aria-activedescendant="selectedResult ? optionId(selectedResult) : undefined"
        >
        <button
          type="button"
          class="flex min-h-11 shrink-0 items-center justify-center font-mono max-lg:min-w-11 text-xs font-bold hover:text-primary"
          aria-label="Fermer le menu"
          @click="emit('close')"
        >
          <X :size="20" class="lg:hidden" aria-hidden="true" />
          <span
            class="border-[1.5px] border-current px-1.5 leading-5 max-lg:hidden"
            >Échap</span
          >
        </button>
      </div>
      <p class="sr-only" role="status">{{ status }}</p>

      <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain">
        <AdminMenuTools v-if="!text" />
        <template v-else>
          <AdminMenuResults
            :id="resultsId"
            :sections="sections"
            :selected="selectedResult?.key ?? ''"
            :option-id="optionId"
            :pending="pending"
            @open="openResult"
          />
          <p
            v-if="failed.length && !pending"
            class="flex flex-wrap items-center gap-x-3 px-4 py-2 text-sm font-semibold text-primary"
            role="alert"
          >
            Recherche des {{ failed.join(' et des ') }} indisponible.
            <button
              type="button"
              class="min-h-11 underline underline-offset-2"
              @click="retry"
            >
              Réessayer
            </button>
          </p>
          <p
            v-else-if="!results.length"
            class="px-4 py-5 text-sm text-muted"
            aria-hidden="true"
          >
            {{ status || 'Aucun résultat' }}
          </p>
        </template>
      </div>

      <div
        v-if="!text"
        class="flex h-12 shrink-0 items-center justify-between border-t-2 border-ink px-4 font-mono text-xs font-bold"
      >
        <NuxtLink
          to="/admin"
          class="inline-flex min-h-11 items-center gap-2 hover:text-primary"
        >
          <House :size="16" aria-hidden="true" />
          Accueil
        </NuxtLink>
        <button
          type="button"
          class="inline-flex min-h-11 items-center gap-2 hover:text-primary"
          @click="leave"
        >
          <LogOut :size="16" aria-hidden="true" />
          Se déconnecter
        </button>
      </div>
    </div>
  </dialog>
</template>
