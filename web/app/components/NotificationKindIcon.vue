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

const props = withDefaults(
  defineProps<{ kind: NotificationKind; size?: 'xs' | 'sm' | 'md' }>(),
  { size: 'md' },
)
const SIZES = {
  xs: { box: 'size-5 border-[1.5px]', icon: 12 },
  sm: { box: 'size-7 border-2', icon: 14 },
  md: { box: 'size-10 border-2', icon: 19 },
} as const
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
    class="grid shrink-0 place-items-center border-ink"
    :class="[
      SIZES[props.size].box,
      isPlanningNotificationKind(props.kind) ? 'bg-accent-line' : 'bg-highlight',
    ]"
  >
    <component :is="ICONS[props.kind]" :size="SIZES[props.size].icon" />
  </span>
</template>
