<script setup lang="ts">
import {
  AlarmClock,
  CalendarX,
  Clapperboard,
  Clock,
  Sparkles,
  Sunrise,
} from '@lucide/vue'
import type { Component } from 'vue'
import type { NotificationKind } from '~/types/notifications'
import { isPlanningNotificationKind } from '~/utils/notifications'

const props = defineProps<{ kind: NotificationKind; small?: boolean }>()
const ICONS = {
  cinema_activity: Sparkles,
  watchlist_screening: Clock,
  director_screening: Clapperboard,
  planning_reminder: AlarmClock,
  planning_change: CalendarX,
  planning_summary: Sunrise,
} as const satisfies Record<NotificationKind, Component>
</script>

<template>
  <span
    aria-hidden="true"
    class="grid shrink-0 place-items-center border-2 border-ink"
    :class="[
      small ? 'size-7' : 'size-10',
      isPlanningNotificationKind(props.kind) ? 'bg-accent-line' : 'bg-highlight',
    ]"
  >
    <component :is="ICONS[props.kind]" :size="small ? 14 : 19" />
  </span>
</template>
