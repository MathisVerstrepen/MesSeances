<script setup lang="ts">
import { Trash2 } from '@lucide/vue'
import type { AdminLocalMovieGroup, AdminLocalMovieMember } from '~/types/api'
import { localMovieGroupTitle } from '~/utils/adminLocalMovieGroups'
import {
  reviewRuntime,
  countLabel,
  providerLabel,
  reviewSourceKey,
} from '~/utils/adminTmdbReview'

// One local film with its sources, alone or beside those to merge with it.
const props = defineProps<{
  group: AdminLocalMovieGroup
  /** Kept by the merge; undefined when there is nothing to merge. */
  kept?: boolean
  radioName: string
  disabled: boolean
  confirming: boolean
}>()
const emit = defineEmits<{
  keep: []
  ask: []
  cancel: []
  unmerge: []
}>()
const { queue } = useAdminTmdbReview()
const title = computed(() => localMovieGroupTitle(props.group))
const job = computed(() =>
  queue.jobByKey.value.get(reviewGroupKey(props.group.local_movie_id)),
)
const confirmButton = useTemplateRef<HTMLButtonElement>('confirmButton')

watch(
  () => props.confirming,
  async (confirming) => {
    await nextTick()
    if (confirming) confirmButton.value?.focus({ preventScroll: true })
  },
)

function role(member: AdminLocalMovieMember): string {
  const key = reviewSourceKey(member)
  if (key === reviewSourceKey(props.group.primary)) return 'Principale'
  // Another source gives the page while the main one is gone.
  return props.group.metadata_source &&
    key === reviewSourceKey(props.group.metadata_source)
    ? 'Fiche'
    : ''
}
</script>

<template>
  <article
    class="self-start border-2 border-ink bg-surface"
    :aria-label="title"
  >
    <header
      class="flex flex-wrap items-start justify-between gap-3 border-b-2 border-ink px-3.5 py-3"
      :class="kept === false ? 'bg-surface' : 'bg-highlight'"
    >
      <div class="min-w-0 flex-1">
        <h3
          class="editorial-heading text-lg leading-tight [overflow-wrap:anywhere]"
        >
          {{ title }}
        </h3>
        <p class="mt-1 text-[13px]">
          {{ group.local_movie_id }} ·
          {{ countLabel(group.members.length, 'film') }}
        </p>
      </div>
      <button
        v-if="!confirming"
        type="button"
        class="editorial-button-danger px-2.5 lg:min-h-[34px] lg:py-1"
        :disabled="disabled || !!job"
        @click="emit('ask')"
      >
        <Trash2 :size="14" aria-hidden="true" />
        Dissocier
        <span class="sr-only">{{ title }}</span>
      </button>
      <div
        v-else
        class="flex w-full flex-wrap items-center gap-2"
        role="group"
        aria-label="Confirmation"
        @keydown.esc.stop.prevent="emit('cancel')"
      >
        <strong class="flex-1 text-sm">Dissocier ce regroupement ?</strong>
        <button
          ref="confirmButton"
          type="button"
          class="editorial-button-danger px-2.5 lg:min-h-[34px] lg:py-1"
          @click="emit('unmerge')"
        >
          Confirmer
        </button>
        <button
          type="button"
          class="editorial-button-outline px-2.5 lg:min-h-[34px] lg:py-1"
          @click="emit('cancel')"
        >
          Annuler
        </button>
      </div>
    </header>
    <AdminTmdbFailure v-if="job?.state === 'failed'" :job="job" />
    <ul class="divide-y divide-zinc-300">
      <li
        v-for="member in group.members"
        :key="reviewSourceKey(member)"
        class="grid grid-cols-[36px_minmax(0,1fr)_auto] items-center gap-2.5 px-3.5 py-2 text-[13px]"
        :class="member.available ? '' : 'bg-canvas'"
      >
        <AdminTmdbPoster
          :src="member.source_poster_url"
          sizes="36px"
          class="w-9 border"
        />
        <div class="min-w-0">
          <strong
            class="block leading-tight [overflow-wrap:anywhere]"
            :class="member.available ? '' : 'font-semibold text-muted'"
            >{{
              member.source_title ?? 'Source indisponible'
            }}</strong
          >
          <span class="text-xs text-muted [overflow-wrap:anywhere]"
            >{{ providerLabel(member.source_provider) }}
            ·
            {{ member.source_movie_id
            }}<template v-if="member.source_runtime_minutes">
              · {{ reviewRuntime(member.source_runtime_minutes) }}</template
            ></span
          >
        </div>
        <span
          class="flex flex-col items-end gap-1 font-mono text-[11.5px] font-bold"
        >
          <span v-if="role(member)">{{ role(member) }}</span>
          <span v-if="!member.available" class="text-primary"
            >Indisponible</span
          >
        </span>
      </li>
    </ul>
    <label
      v-if="kept !== undefined"
      class="flex min-h-11 cursor-pointer items-center gap-2.5 border-t-2 border-ink px-3.5 text-sm font-semibold lg:min-h-10"
    >
      <AdminTmdbCheck
        type="radio"
        :name="radioName"
        :checked="kept"
        :disabled="disabled"
        @change="emit('keep')"
      />
      Conserver ce regroupement
      <span class="sr-only">: {{ title }}</span>
    </label>
  </article>
</template>
