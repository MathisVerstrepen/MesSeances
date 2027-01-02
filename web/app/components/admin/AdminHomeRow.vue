<script setup lang="ts">
import { AlertTriangle, ChevronRight } from '@lucide/vue'
import {
  fitAdminHomeItems,
  type AdminHomeCount,
  type AdminHomeRow,
} from '~/utils/adminHome'
import { formatCount } from '~/utils/adminTmdbReview'
import { ADMIN_TOOL_DIGITS, type AdminTool } from '~/utils/adminTools'

// One tool: its name opens it, its numbers open their list, its items their
// record.
const props = defineProps<{
  tool: AdminTool
  digit: number
  /** Null until the first answer. */
  row: AdminHomeRow | null
  /** Nothing could be read at all. */
  failed: boolean
  retrying: boolean
  /** Items beside the numbers; none on a narrow screen. */
  columns: number
}>()
const emit = defineEmits<{ retry: [] }>()

const unavailable = computed(() =>
  props.row ? props.row.counts === null : props.failed,
)
/** Rows with posters. */
const films = computed(
  () => props.tool.group === 'Films' && props.tool.key !== 'ratings',
)
const broken = computed(
  () =>
    props.row?.counts?.some(
      (count) => count.tone === 'failed' && count.value > 0,
    ) ?? false,
)
const items = computed(() =>
  fitAdminHomeItems(props.row?.items ?? [], props.columns),
)

/** On a phone the number and its label are one button. */
function countClass({ tone, value }: AdminHomeCount): string {
  if (!value) return 'text-muted max-lg:border-line-hover'
  if (tone === 'failed')
    return 'font-bold text-primary max-lg:border-primary max-lg:bg-primary max-lg:text-white'
  return tone === 'attention' ? 'max-lg:bg-amber-200' : ''
}

function valueClass({ tone, value }: AdminHomeCount): string {
  if (!value) return 'font-normal'
  if (tone === 'failed') return 'font-bold lg:bg-primary lg:text-white'
  return tone === 'attention' ? 'font-bold lg:bg-amber-200' : 'font-bold'
}
</script>

<template>
  <div
    class="not-last:border-b not-last:border-line-hover lg:grid lg:grid-cols-[300px_200px_minmax(0,1fr)] min-[100rem]:grid-cols-[352px_220px_minmax(0,1fr)]"
    :class="[
      row && !row.counts?.length && !unavailable ? 'border-t-2 border-t-ink' : '',
      tool.key === 'accounts'
        ? 'lg:h-10 min-[100rem]:h-[46px]'
        : films
          ? 'lg:min-h-[72px] lg:flex-[8]'
          : 'lg:min-h-[62px] lg:flex-[6]',
      broken ? 'bg-primary-soft shadow-[inset_6px_0_0_#991b1b]' : '',
    ]"
  >
    <NuxtLink
      :to="tool.path"
      class="flex items-center gap-3 px-3 transition-colors focus-visible:ring-inset focus-visible:ring-offset-0 max-lg:min-h-14 max-lg:justify-between lg:pr-2 min-[100rem]:px-3.5"
      :class="broken ? 'hover:shadow-[inset_6px_0_0_#991b1b,inset_0_0_0_2px_#991b1b]' : 'hover:bg-accent-soft'"
    >
      <AdminTmdbKey
        :label="String(digit % ADMIN_TOOL_DIGITS)"
        class="shrink-0 text-muted"
        :class="digit > ADMIN_TOOL_DIGITS ? 'invisible' : ''"
      />
      <span class="min-w-0">
        <span
          class="editorial-heading block text-[17px] lg:text-[15px] min-[100rem]:text-[17px]"
          >{{
            tool.name
          }}</span
        >
        <span
          v-if="row?.subtitle"
          class="block font-mono text-xs leading-[18px] text-zinc-600"
          >{{
            row.subtitle
          }}</span
        >
      </span>
      <ChevronRight :size="16" class="shrink-0 lg:hidden" aria-hidden="true" />
    </NuxtLink>

    <p
      v-if="unavailable"
      class="flex items-center border-line px-3 text-sm font-semibold text-primary max-lg:pb-2.5 lg:col-span-2 lg:border-l"
    >
      <button
        type="button"
        class="min-h-11 text-left underline underline-offset-2 disabled:opacity-50"
        :disabled="retrying"
        @click="emit('retry')"
      >
        Indisponible, réessayer<span class="sr-only"> : {{ tool.name }}</span>
      </button>
    </p>
    <template v-else-if="!row">
      <div
        class="flex flex-col justify-center gap-2 border-line px-5 max-lg:pb-3 lg:border-x"
        aria-hidden="true"
      >
        <span class="skeleton h-5 w-32" />
      </div>
      <div class="flex items-center gap-5 px-3.5 max-lg:hidden">
        <span
          v-for="column in columns"
          :key="column"
          class="skeleton h-8 flex-1"
          aria-hidden="true"
        />
      </div>
    </template>
    <template v-else>
      <ul
        v-if="row.counts?.length"
        class="flex border-line max-lg:flex-wrap max-lg:gap-2 max-lg:px-3 max-lg:pb-2.5 lg:flex-col lg:justify-center lg:border-x"
      >
        <li v-for="count in row.counts" :key="count.label">
          <NuxtLink
            :to="count.to"
            class="items-center transition-colors focus-visible:ring-inset focus-visible:ring-offset-0 max-lg:inline-flex max-lg:h-11 max-lg:gap-2 max-lg:border-2 max-lg:border-ink max-lg:px-2.5 max-lg:text-[13px] lg:grid lg:h-[27px] lg:grid-cols-[70px_minmax(0,1fr)] lg:gap-[5px] lg:text-[13px] lg:hover:underline min-[100rem]:h-[30px] min-[100rem]:grid-cols-[82px_minmax(0,1fr)] min-[100rem]:text-sm"
            :class="countClass(count)"
          >
            <span class="text-right font-mono text-[15px] tabular-nums"
              ><span
                class="inline-block py-px lg:px-[5px]"
                :class="valueClass(count)"
                >{{
                  formatCount(count.value)
                }}</span
              ></span
            >
            {{ count.label }}
          </NuxtLink>
        </li>
      </ul>
      <ul
        v-if="columns && items.length"
        class="grid px-1 max-lg:hidden"
        :style="{ gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))` }"
        :aria-label="`À traiter : ${tool.name}`"
      >
        <li
          v-for="item in items"
          :key="item.key"
          class="flex min-w-0"
          :class="item.failed ? 'col-span-2' : ''"
        >
          <NuxtLink
            :to="item.to"
            :title="item.title"
            class="flex min-w-0 flex-1 items-center gap-[11px] px-2 transition-colors focus-visible:ring-inset focus-visible:ring-offset-0 min-[100rem]:px-2.5"
            :class="broken ? 'hover:underline' : 'hover:bg-accent-soft'"
          >
            <AlertTriangle
              v-if="item.failed"
              :size="20"
              class="shrink-0 text-primary"
              aria-hidden="true"
            />
            <AdminTmdbPoster
              v-if="item.poster !== undefined"
              class="h-[54px] w-9 border-2 min-[100rem]:h-[62px] min-[100rem]:w-[42px]"
              :src="item.poster"
              sizes="42px"
              :icon-size="18"
            />
            <span class="min-w-0">
              <span
                class="text-sm leading-[18px] font-bold"
                :class="films ? 'line-clamp-2' : 'block truncate'"
                >{{
                  item.title
                }}</span
              >
              <span
                class="block truncate font-mono text-xs leading-[17px]"
                :class="item.failed ? 'text-primary' : 'text-zinc-600'"
              >
                <template v-if="item.soon"
                  ><strong class="mr-1 bg-amber-200 pr-1 text-ink">{{
                    item.soon
                  }}</strong>{{ item.detail ? '· ' : '' }}</template
                >{{ item.detail }}
              </span>
            </span>
          </NuxtLink>
        </li>
      </ul>
    </template>
  </div>
</template>
