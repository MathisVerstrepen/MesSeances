<script setup lang="ts">
import type { AdminMenuResult, AdminMenuSection } from '~/utils/adminMenuSearch'
import { formatCount } from '~/utils/adminTmdbReview'

// The keyboard stays in the search field, which names the selected row.
defineProps<{
  sections: AdminMenuSection[]
  selected: string
  optionId: (result: AdminMenuResult) => string
  /** The films and cinemas still answer the previous text. */
  pending: boolean
}>()
const emit = defineEmits<{ open: [result: AdminMenuResult] }>()

function shown(section: AdminMenuSection): string {
  const count = formatCount(section.results.length)
  return section.total > section.results.length
    ? `${count} sur ${formatCount(section.total)}`
    : count
}

function openRow(event: MouseEvent, result: AdminMenuResult) {
  if (event.target instanceof Element && event.target.closest('a')) return
  emit('open', result)
}
</script>

<template>
  <div
    role="grid"
    aria-label="Résultats"
    :aria-busy="pending"
    aria-readonly="true"
  >
    <div
      v-for="section in sections"
      :key="section.label"
      role="rowgroup"
      :aria-label="`${section.label}, ${shown(section)}`"
      class="not-first:border-t-2 not-first:border-ink"
      :class="pending && section.label !== 'Pages' ? 'opacity-60' : ''"
    >
      <p
        class="flex h-[30px] items-center justify-between border-b-2 border-ink bg-highlight px-4 font-mono text-xs font-bold"
        aria-hidden="true"
      >
        {{ section.label }}
        <span v-if="section.label !== 'Pages'">{{ shown(section) }}</span>
      </p>
      <div
        v-for="result in section.results"
        :id="optionId(result)"
        :key="result.key"
        role="row"
        :aria-selected="result.key === selected"
        class="flex min-h-[54px] cursor-pointer items-center gap-3 px-4 not-last:border-b not-last:border-line hover:bg-accent-soft max-sm:flex-wrap max-sm:py-2"
        :class="result.key === selected ? 'bg-highlight/40 shadow-[inset_4px_0_0_#27272a]' : ''"
        @click="openRow($event, result)"
      >
        <AdminTmdbPoster
          v-if="result.poster !== undefined"
          class="h-[42px] w-7 border-[1.5px]"
          :src="result.poster"
          sizes="28px"
        />
        <div
          role="gridcell"
          class="min-w-0 flex-1 leading-tight max-sm:basis-[70%]"
        >
          <p class="truncate text-[14.5px] font-bold">{{ result.title }}</p>
          <p v-if="result.detail" class="truncate font-mono text-xs text-muted">
            {{ result.detail }}
          </p>
        </div>
        <div class="flex shrink-0 gap-2">
          <span
            v-for="(action, index) in result.actions"
            :key="action.label"
            role="gridcell"
          >
            <NuxtLink
              :to="action.to"
              class="inline-flex min-h-8 items-center gap-2 border-[1.5px] border-ink px-2.5 font-mono text-xs font-bold transition-colors max-sm:min-h-11"
              :class="[
                index === 0 && result.key === selected
                  ? 'bg-ink text-white hover:bg-primary'
                  : 'bg-surface hover:bg-highlight',
                action.missing && result.key !== selected ? 'text-primary' : '',
              ]"
            >
              {{ action.label }}
              <span class="sr-only">{{ result.title }}</span>
              <AdminTmdbKey
                v-if="index === 0 && result.key === selected"
                label="↵"
              />
            </NuxtLink>
          </span>
        </div>
      </div>
    </div>
  </div>
</template>
