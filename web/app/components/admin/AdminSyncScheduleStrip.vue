<script setup lang="ts">
import {
  buildScheduleStrip,
  STRIP_CUT,
  stripLength,
  stripMinuteAt,
  stripPosition,
  stripTicks,
  type AdminSyncScheduleRow,
  type StripBlock,
} from '~/utils/adminSyncSchedulePlan'
import { formatClock } from '~/utils/adminSyncScheduleTime'

// Every run of the day on one line, since only one sync runs at a time.
const props = defineProps<{
  rows: readonly AdminSyncScheduleRow[]
  weekday: number | null
  openKey: string | null
}>()
const emit = defineEmits<{ open: [key: string]; add: [time: string] }>()

const strip = computed(() => buildScheduleStrip(props.rows, props.weekday))
const windows = computed(() => strip.value.windows)
const ticks = computed(() => stripTicks(windows.value))
const cuts = computed(() => windows.value.slice(0, -1))
const pointed = ref<number | null>(null)

function minuteAt(event: MouseEvent): number {
  const lane = event.currentTarget
  if (!(lane instanceof HTMLElement)) return 0
  const { left, width } = lane.getBoundingClientRect()
  return stripMinuteAt(windows.value, event.clientX - left, width)
}

function blockClass(block: StripBlock): string {
  if (block.failed) return 'border-primary bg-primary'
  if (block.waiting) return 'border-amber-800 bg-amber-200'
  if (block.unknown) return 'border-ink bg-surface'
  return 'border-ink bg-ink hover:border-accent hover:bg-accent'
}

function blockTitle(block: StripBlock): string {
  if (block.failed) return `${block.label} · dernier essai en échec`
  return block.waiting ? `${block.label} · attend la précédente` : block.label
}
</script>

<template>
  <!-- The rows and the "Ajouter" button do the same from the keyboard. -->
  <div
    class="relative h-[46px] cursor-copy overflow-hidden border-b-2 border-ink bg-surface"
    role="group"
    aria-label="Exécutions de la journée"
    @click="emit('add', formatClock(minuteAt($event)))"
    @mousemove="pointed = minuteAt($event)"
    @mouseleave="pointed = null"
  >
    <template v-for="tick in ticks" :key="tick.minute">
      <span
        class="absolute inset-y-0 w-px"
        :class="tick.hour ? 'bg-line-hover/60' : 'bg-line'"
        :style="{ left: stripPosition(windows, tick.minute) }"
      />
      <span
        v-if="tick.label"
        class="absolute top-0.5 pl-1 font-mono text-[10.5px] leading-[13px] font-bold text-muted"
        :class="{ '@max-[1300px]/plan:hidden': tick.minor }"
        :style="{ left: stripPosition(windows, tick.minute) }"
        >{{
          tick.label
        }}</span
      >
    </template>
    <span
      v-for="cut in cuts"
      :key="cut.through"
      class="absolute inset-y-0 border-x border-line-hover bg-[repeating-linear-gradient(135deg,var(--color-line)_0_4px,white_4px_8px)]"
      :style="{
        left: `calc(${stripPosition(windows, cut.through)} + 4px)`,
        width: `${STRIP_CUT - 8}px`,
      }"
    />
    <span
      v-if="pointed !== null"
      class="pointer-events-none absolute bottom-0 z-10 border-l-2 border-accent bg-surface px-1 font-mono text-[10.5px] leading-[13px] font-bold text-accent"
      :class="{ '-translate-x-full border-r-2 border-l-0': pointed > 1200 }"
      :style="{ left: stripPosition(windows, pointed) }"
      >+ {{ formatClock(pointed) }}</span
    >
    <template v-for="block in strip.blocks" :key="block.id">
      <span
        v-if="block.overflow"
        class="absolute top-[19px] z-1 h-5 border-[1.5px] border-l-0 border-amber-800 bg-amber-200"
        :style="{
          left: stripPosition(windows, block.start + block.minutes),
          width: stripLength(windows, block.overflow),
        }"
      />
      <button
        type="button"
        tabindex="-1"
        class="absolute top-[19px] h-5 cursor-pointer border-[1.5px]"
        :class="[
          blockClass(block),
          block.key === openKey
            ? 'z-4 outline-[3px] outline-offset-1 outline-highlight'
            : 'z-2',
        ]"
        :style="{
          left: stripPosition(windows, block.start),
          width: `max(${block.unknown ? 8 : 4}px, ${stripLength(windows, block.minutes)})`,
        }"
        :aria-label="blockTitle(block)"
        :title="blockTitle(block)"
        @click.stop="emit('open', block.key)"
        @mousemove.stop="pointed = null"
      />
    </template>
  </div>
</template>
