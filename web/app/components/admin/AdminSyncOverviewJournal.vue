<script setup lang="ts">
import { joinAdminSyncLog } from '~/utils/adminSyncLog'
import { readJournalLine } from '~/utils/adminSyncOverviewJournal'

const props = defineProps<{
  log: readonly string[]
  attempt: string
  /** Cause already shown above the journal. */
  shownDetail: string
}>()
const lines = computed(() => props.log.map(readJournalLine))
const copyState = ref<'idle' | 'copied' | 'failed'>('idle')
const COPY_LABELS = {
  idle: 'Copier',
  copied: 'Copié',
  failed: 'Copie refusée',
} as const

/** The original lines: they carry more than what is shown. */
async function copy() {
  try {
    await navigator.clipboard.writeText(joinAdminSyncLog(props.log))
    copyState.value = 'copied'
  } catch {
    copyState.value = 'failed'
  }
}

watch(
  () => props.log,
  () => {
    copyState.value = 'idle'
  },
)
</script>

<template>
  <section class="px-3.5 py-3">
    <div class="mb-1 flex items-center justify-between font-mono text-[11px]">
      <h3 class="font-bold">Journal{{ attempt }}</h3>
      <button
        type="button"
        class="min-h-11 pl-4 font-bold underline underline-offset-4 hover:text-primary xl:min-h-0"
        @click="copy"
      >
        <span aria-live="polite">{{ COPY_LABELS[copyState] }}</span>
      </button>
    </div>
    <ol class="font-mono text-[11px] leading-[1.5] [overflow-wrap:anywhere]">
      <li
        v-for="(line, index) in lines"
        :key="index"
        class="whitespace-pre-wrap"
        :class="line.time ? 'grid grid-cols-[4.75rem_minmax(0,1fr)]' : ''"
      >
        <span v-if="line.time" class="text-muted">{{ line.time }}</span>
        <span>
          <span :class="{ 'font-bold text-primary': line.error }">{{
            line.message
          }}</span>
          <span v-if="line.counters" class="block">{{ line.counters }}</span>
          <span
            v-if="line.detail && line.detail !== shownDetail"
            class="block"
            >{{
              line.detail
            }}</span
          >
        </span>
      </li>
    </ol>
  </section>
</template>
