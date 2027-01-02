<script setup lang="ts">
import { ArrowUpRight } from '@lucide/vue'
import type {
  AdminDataQualityAlert,
  AdminDataQualityDismissal,
} from '~/types/api'
import { adminDataQualitySourceLink } from '~/utils/adminDataQuality'
import { cityBeside } from '~/utils/adminHome'
import { sourceName } from '~/utils/adminSyncOverview'
import { parisDate, shortDate } from '~/utils/adminUpcomingView'

// One alert, open or declared normal. The action depends on the list.
const props = defineProps<{
  alert: AdminDataQualityAlert | AdminDataQualityDismissal
  /** Name of the check, when the list mixes them. */
  check?: string
  /** The alert the address asks for. */
  current: boolean
  now: number
}>()

const dismissal = computed(() => ('reason' in props.alert ? props.alert : null))
const today = computed(() => parisDate(new Date(props.now)))
const day = (date: string) => shortDate(date, today.value)
const moment = (instant: string) => day(parisDate(new Date(instant)))
const place = computed(() =>
  [cityBeside(props.alert), sourceName(props.alert.provider)]
    .filter(Boolean)
    .join(' · '),
)
const link =
  'inline-flex min-h-11 items-center gap-1 font-mono text-xs font-bold underline underline-offset-4 hover:text-primary lg:min-h-9'
</script>

<template>
  <li
    :id="`alerte-${alert.id}`"
    class="grid gap-x-5 gap-y-1 px-3 py-2.5 not-last:border-b not-last:border-line-hover lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)_auto] lg:items-center lg:px-3.5 lg:py-1.5"
    :class="current ? 'bg-highlight/40 shadow-[inset_4px_0_0_#27272a]' : ''"
    :aria-current="current ? 'true' : undefined"
  >
    <div class="min-w-0">
      <h3 class="font-bold [overflow-wrap:anywhere]">{{ alert.name }}</h3>
      <p class="font-mono text-xs text-zinc-600">{{ place }}</p>
    </div>
    <div class="min-w-0 text-sm [overflow-wrap:anywhere]">
      <p v-if="check" class="font-mono text-xs font-bold">{{ check }}</p>
      <p>{{ alert.message }}</p>
      <p v-if="!dismissal" class="font-mono text-xs text-zinc-600">
        depuis le
        <time :datetime="alert.since">{{ moment(alert.since) }}</time>
      </p>
      <template v-else>
        <p class="font-semibold">« {{ dismissal.reason }} »</p>
        <p class="font-mono text-xs text-zinc-600">
          Écartée le
          <time :datetime="dismissal.dismissed_at">{{
            moment(dismissal.dismissed_at)
          }}</time>
          ·
          <template v-if="dismissal.until"
            >jusqu’au
            <time :datetime="dismissal.until">{{
              day(dismissal.until)
            }}</time></template
          ><template v-else>sans date de fin</template
          ><template v-if="dismissal.closed"> · problème disparu</template>
        </p>
      </template>
    </div>
    <div class="flex flex-wrap items-center gap-x-4 gap-y-1 lg:justify-end">
      <NuxtLink
        v-if="alert.published"
        :to="`/cinema/${encodeURIComponent(alert.theater_id)}`"
        :class="link"
      >
        Page<span class="sr-only"> de {{ alert.name }}</span>
        <ArrowUpRight :size="13" stroke-width="2.25" aria-hidden="true" />
      </NuxtLink>
      <NuxtLink :to="adminDataQualitySourceLink(alert)" :class="link">
        Source<span class="sr-only"> de {{ alert.name }}</span>
        <ArrowUpRight :size="13" stroke-width="2.25" aria-hidden="true" />
      </NuxtLink>
      <slot />
    </div>
  </li>
</template>
