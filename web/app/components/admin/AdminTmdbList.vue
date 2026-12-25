<script setup lang="ts">
import { LoaderCircle, Search } from '@lucide/vue'
import {
  countLabel,
  formatCount,
  type ReviewListRow,
  type ReviewListSection,
} from '~/utils/adminTmdbReview'

const props = withDefaults(
  defineProps<{
    sections: ReviewListSection[]
    current: string | null
    searchLabel: string
    /** Read for the first time: nothing to show yet. */
    loading: boolean
    error: string
    emptyText: string
    checked?: ReadonlySet<string>
    checkable?: boolean
    posters?: boolean
    checkedNoun?: string
  }>(),
  {
    checked: () => new Set<string>(),
    checkable: false,
    posters: true,
    checkedNoun: 'sélectionné',
  },
)
const search = defineModel<string>('search', { required: true })
const emit = defineEmits<{
  open: [key: string]
  toggle: [key: string]
  clear: []
  retry: []
}>()

const { queue, notice } = useAdminTmdbReview()
const list = useTemplateRef<HTMLElement>('list')
const searchId = useId()

const rows = computed(() => props.sections.flatMap((section) => section.rows))
const position = computed(() =>
  rows.value.findIndex((row) => row.key === props.current),
)

function state(row: ReviewListRow) {
  return queue.jobByKey.value.get(row.key)?.state
}

/** Keeps the current film in sight without moving the page itself. */
function reveal(center = false) {
  const container = list.value
  const row = container?.querySelector<HTMLElement>('[data-current="true"]')
  if (!container || !row || container.scrollHeight <= container.clientHeight)
    return
  const top = row.offsetTop
  const bottom = top + row.offsetHeight
  // A section header stays on top of the rows.
  const header = 28
  if (center)
    container.scrollTop = top - (container.clientHeight - row.offsetHeight) / 2
  else if (top - header < container.scrollTop)
    container.scrollTop = top - header
  else if (bottom > container.scrollTop + container.clientHeight)
    container.scrollTop = bottom - container.clientHeight
}

watch(
  () => props.current,
  () => reveal(),
  { flush: 'post' },
)
onMounted(() => reveal(true))
</script>

<template>
  <div class="flex flex-col gap-2.5 border-b-2 border-ink px-3.5 py-3">
    <div class="relative">
      <label :for="searchId" class="sr-only">{{ searchLabel }}</label>
      <Search
        :size="16"
        class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted"
        aria-hidden="true"
      />
      <input
        :id="searchId"
        v-model="search"
        type="search"
        maxlength="1024"
        autocomplete="off"
        :placeholder="searchLabel"
        class="editorial-field pl-9 lg:min-h-10"
      >
    </div>
    <slot name="filters" />
  </div>

  <div
    ref="list"
    class="relative lg:min-h-0 lg:flex-1 lg:overflow-y-auto lg:overscroll-contain"
  >
    <div
      v-if="error"
      class="editorial-alert m-3.5 flex flex-col items-start gap-3 p-3"
      role="alert"
    >
      {{ error }}
      <button
        type="button"
        class="editorial-button-outline"
        @click="emit('retry')"
      >
        Réessayer
      </button>
    </div>
    <div v-if="loading && !rows.length" role="status">
      <span class="sr-only">Chargement de la liste…</span>
      <div
        v-for="index in 14"
        :key="index"
        class="flex h-14 items-center gap-2.5 border-b border-line px-3.5 lg:h-[46px]"
        aria-hidden="true"
      >
        <span class="skeleton h-9 w-[26px]" />
        <span class="skeleton h-4 flex-1" />
      </div>
    </div>
    <p
      v-else-if="!rows.length && !error"
      class="px-3.5 py-6 text-sm text-muted"
      role="status"
    >
      {{ emptyText }}
    </p>
    <template v-for="section in sections" :key="section.key">
      <h2
        v-if="section.label"
        class="sticky top-0 z-10 flex justify-between border-b border-ink bg-subtle px-3.5 py-1 font-mono text-xs font-bold"
      >
        <span>{{ section.label }}</span>
        <span>{{ formatCount(section.rows.length) }}</span>
      </h2>
      <ul>
        <li
          v-for="row in section.rows"
          :key="row.key"
          :data-current="row.key === current"
          class="flex h-14 items-stretch border-b border-zinc-300 [contain-intrinsic-size:auto_46px] [content-visibility:auto] lg:h-[46px]"
          :class="
            row.key === current
              ? 'bg-surface lg:bg-highlight lg:shadow-[inset_5px_0_0_#27272a]'
              : state(row)
                ? 'bg-canvas'
                : 'bg-surface hover:bg-highlight/20'
          "
        >
          <label
            v-if="checkable"
            class="flex w-11 shrink-0 cursor-pointer items-center justify-center"
          >
            <span class="sr-only">Sélectionner {{ row.title }}</span>
            <AdminTmdbCheck
              type="checkbox"
              :checked="checked.has(row.key)"
              :disabled="!!state(row)"
              @change="emit('toggle', row.key)"
            />
          </label>
          <button
            type="button"
            data-review-row
            :aria-current="row.key === current ? 'true' : undefined"
            class="grid min-w-0 flex-1 cursor-pointer items-center gap-2.5 pr-3.5 text-left focus-visible:ring-inset focus-visible:ring-offset-0"
            :class="[
              checkable ? '' : 'pl-3.5',
              posters
                ? 'grid-cols-[26px_minmax(0,1fr)_auto]'
                : 'grid-cols-[minmax(0,1fr)_auto]',
            ]"
            @click="emit('open', row.key)"
          >
            <AdminTmdbPoster
              v-if="posters"
              :src="row.poster"
              sizes="26px"
              :icon-size="11"
              class="h-[38px] w-[26px] border"
            />
            <span class="min-w-0">
              <span
                class="block truncate text-[13px] leading-tight"
                :class="
                  state(row)
                    ? 'font-medium text-muted'
                    : 'font-semibold text-ink'
                "
                >{{
                  row.title
                }}</span
              >
              <span
                class="block truncate text-xs leading-tight"
                :class="
                  row.key === current ? 'text-muted lg:text-ink' : 'text-muted'
                "
                >{{ row.meta
                }}<template v-if="row.alert">
                  ·
                  <strong class="text-primary">{{
                    row.alert
                  }}</strong></template
                ></span
              >
            </span>
            <span
              v-if="state(row) === 'failed'"
              class="border-2 border-primary bg-primary-soft px-1.5 font-mono text-[11.5px] font-bold text-primary"
              >Échec</span
            >
            <span
              v-else-if="state(row)"
              class="flex items-center gap-1.5 font-mono text-xs font-bold"
            >
              <LoaderCircle
                :size="14"
                class="motion-safe:animate-spin"
                aria-hidden="true"
              />
              Envoi
            </span>
            <span v-else class="font-mono text-xs font-bold tabular-nums">{{
              row.badge
            }}</span>
          </button>
        </li>
      </ul>
    </template>
  </div>

  <div
    class="border-t-2 border-ink bg-canvas px-3.5 py-2 font-mono text-xs font-bold max-lg:sticky max-lg:bottom-0 max-lg:z-10"
  >
    <p
      v-if="notice"
      class="mb-1 font-sans font-normal text-primary"
      role="status"
    >
      {{ notice }}
    </p>
    <div class="flex min-h-5 items-center justify-between gap-3">
      <span v-if="checked.size" class="flex gap-3">
        {{ countLabel(checked.size, checkedNoun) }}
        <button
          type="button"
          class="cursor-pointer text-muted underline underline-offset-2 hover:text-ink"
          @click="emit('clear')"
        >
          Effacer
        </button>
      </span>
      <slot v-else name="position">
        <span class="tabular-nums"
          >{{ rows.length ? formatCount(position + 1) : 0 }}
          /
          {{ formatCount(rows.length) }}</span
        >
      </slot>
      <span class="flex items-center gap-3">
        <span v-if="queue.sending.value" class="text-muted" role="status"
          >{{ queue.sending.value }}
          envoi{{ queue.sending.value > 1 ? 's' : '' }}
          en cours</span
        >
        <button
          v-if="queue.failed.value.length"
          type="button"
          class="cursor-pointer text-primary underline-offset-2 hover:underline"
          @click="queue.retry()"
        >
          {{ queue.failed.value.length }}
          échec{{ queue.failed.value.length > 1 ? 's' : '' }} · Réessayer
        </button>
        <slot name="pages" />
      </span>
    </div>
  </div>
</template>
