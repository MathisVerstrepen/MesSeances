<script setup lang="ts">
import type { AdminTheater } from '~/types/api'
import type { AdminCinemaChange } from '~/composables/useAdminCinemaChanges'
import { cinemaCount, isSmallCinemaPhoto } from '~/utils/adminCinemaFilters'
import AdminCinemaAssociate from './AdminCinemaAssociate.vue'

/** A file of the batch whose cinema is not known yet. */
const props = defineProps<{
  change: AdminCinemaChange
  cinemas: AdminTheater[]
  taken: ReadonlySet<string>
  position: number
  count: number
}>()
const emit = defineEmits<{
  step: [delta: -1 | 1]
  associate: [cinema: string]
  remove: []
}>()

const associate =
  useTemplateRef<InstanceType<typeof AdminCinemaAssociate>>('associate')
const details = computed(() => {
  const { photo } = props.change
  if (!photo) return ''
  return `${cinemaCount(photo.width)} × ${cinemaCount(photo.height)} px${
    isSmallCinemaPhoto(photo.width) ? ' · Trop petite, 1 800 px conseillés' : ''
  }`
})

defineExpose({ focusSearch: () => associate.value?.focus() })
</script>

<template>
  <section
    class="flex min-h-0 min-w-0 flex-col border-2 border-ink bg-surface shadow-[5px_5px_0_#27272a]"
    :aria-label="change.source"
  >
    <AdminCinemaPanelHeader
      :title="change.source"
      :subtitle="details"
      :narrow="false"
      :position="position"
      :count="count"
      @step="emit('step', $event)"
    />
    <div
      class="grid min-h-0 flex-1 gap-4 overflow-y-auto p-4 py-3 min-[100rem]:gap-[18px]"
      :class="change.photo ? 'grid-cols-[minmax(0,1fr)_240px] xl:grid-cols-[minmax(0,1fr)_318px] min-[100rem]:grid-cols-[minmax(0,1fr)_440px]' : ''"
    >
      <template v-if="change.photo">
        <div class="min-h-0 border-2 border-ink bg-[#e8e6df]">
          <img
            :src="change.photo.url"
            :alt="change.source"
            class="h-full w-full object-contain"
          >
        </div>
        <AdminCinemaAssociate
          :key="change.id"
          ref="associate"
          :file="change.source"
          :cinemas="cinemas"
          :taken="taken"
          @associate="emit('associate', $event)"
        />
      </template>
      <p v-else class="editorial-alert h-fit p-3" role="alert">
        {{ change.error }}
      </p>
    </div>
    <div class="flex shrink-0 border-t-2 border-ink px-3.5 py-2">
      <button
        type="button"
        class="editorial-button-outline"
        @click="emit('remove')"
      >
        Retirer du lot
      </button>
    </div>
  </section>
</template>
