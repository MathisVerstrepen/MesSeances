<script setup lang="ts">
import { Check, ChevronLeft, ChevronRight, X } from '@lucide/vue'
import type {
  UpcomingReviewEntry,
  UpcomingReviewStep,
} from '~/composables/useAdminUpcomingMovies'
import { formatCount } from '~/utils/adminTmdbReview'

// Under the list: the batch, the last decision, what needs another look, and
// the pages.
const props = defineProps<{
  checked: number
  /** From 1, over every page; 0 when no film is open. */
  position: number
  total: number
  page: number
  pages: number
  step: UpcomingReviewStep | null
  problems: readonly UpcomingReviewEntry[]
  notice: string
  disabled: boolean
  loading: boolean
}>()
const emit = defineEmits<{
  clear: []
  choose: [choice: 'approved' | 'excluded']
  undo: []
  problem: []
  page: [page: number]
}>()

const problem = computed(() => {
  const count = props.problems.length
  if (!count) return ''
  return props.problems.every((entry) => entry.state === 'conflict')
    ? `${count} ${count > 1 ? 'films' : 'film'} à revoir`
    : `${count} ${count > 1 ? 'décisions' : 'décision'} à vérifier`
})
/** Nothing to say on a narrow screen, where the position means nothing. */
const quiet = computed(
  () =>
    !props.checked &&
    !props.step &&
    !problem.value &&
    !props.notice &&
    props.pages < 2,
)
</script>

<template>
  <div
    class="flex min-h-11 flex-wrap items-center gap-x-4 gap-y-1 border-t-2 border-ink bg-canvas px-4 py-1 font-mono text-xs font-bold max-lg:sticky max-lg:bottom-0 max-lg:z-10 lg:flex-nowrap lg:px-6 lg:py-0"
    :class="quiet ? 'max-lg:hidden' : ''"
  >
    <template v-if="checked">
      <span role="status"
        >{{ formatCount(checked) }}
        {{ checked > 1 ? 'sélectionnés' : 'sélectionné' }}</span
      >
      <button
        type="button"
        class="editorial-button-outline px-3 lg:min-h-[30px] lg:py-0"
        @click="emit('clear')"
      >
        Tout désélectionner
      </button>
      <button
        type="button"
        class="editorial-button-outline ml-auto px-3 lg:min-h-[30px] lg:py-0"
        :disabled="disabled"
        @click="emit('choose', 'approved')"
      >
        <Check :size="13" aria-hidden="true" />
        Garder {{ formatCount(checked) }}
        <AdminTmdbKey label="G" />
      </button>
      <button
        type="button"
        class="editorial-button-danger px-3 lg:min-h-[30px] lg:py-0"
        :disabled="disabled"
        @click="emit('choose', 'excluded')"
      >
        <X :size="13" aria-hidden="true" />
        Exclure {{ formatCount(checked) }}
        <AdminTmdbKey label="E" />
      </button>
    </template>
    <template v-else>
      <AdminUpcomingUndo
        v-if="step"
        :step="step"
        :disabled="disabled"
        @undo="emit('undo')"
      />
      <span v-else-if="position" class="tabular-nums max-lg:hidden"
        >{{ formatCount(position) }}
        / {{ formatCount(total) }}</span
      >
      <span v-if="notice" class="text-primary" role="status">{{ notice }}</span>
      <button
        v-if="problem"
        type="button"
        class="ml-auto min-h-11 cursor-pointer text-primary underline-offset-2 hover:underline lg:min-h-[30px]"
        @click="emit('problem')"
      >
        {{ problem }}
      </button>
      <nav
        v-if="pages > 1"
        aria-label="Pagination des sorties"
        class="flex shrink-0 items-center gap-2"
        :class="problem ? '' : 'ml-auto'"
      >
        <button
          type="button"
          class="editorial-button-outline size-11 p-0 lg:size-[30px] lg:min-h-0"
          aria-label="Page précédente"
          :disabled="loading || page <= 1"
          @click="emit('page', page - 1)"
        >
          <ChevronLeft :size="16" aria-hidden="true" />
        </button>
        <span class="tabular-nums">Page {{ page }} / {{ pages }}</span>
        <button
          type="button"
          class="editorial-button-outline size-11 p-0 lg:size-[30px] lg:min-h-0"
          aria-label="Page suivante"
          :disabled="loading || page >= pages"
          @click="emit('page', page + 1)"
        >
          <ChevronRight :size="16" aria-hidden="true" />
        </button>
      </nav>
    </template>
  </div>
</template>
