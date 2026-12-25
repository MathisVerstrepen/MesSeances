<script setup lang="ts">
import type { AdminMovieItem } from '~/types/api'
import type { AdminMovieDrafts } from '~/composables/useAdminMovieDrafts'
import AdminMoviePanel from './AdminMoviePanel.vue'

/** The movie panel over the whole screen of a phone. */
defineProps<{ item: AdminMovieItem; drafts: AdminMovieDrafts }>()
const emit = defineEmits<{ close: []; save: [] }>()

const dialog = ref<HTMLDialogElement | null>(null)
const { keepFocusWithin } = useModalDialog(dialog)
</script>

<template>
  <dialog
    ref="dialog"
    data-movie-dialog
    class="m-0 h-dvh max-h-none w-screen max-w-none bg-surface text-ink"
    :aria-label="item.values.title"
    @keydown="keepFocusWithin"
    @cancel.prevent="emit('close')"
  >
    <AdminMoviePanel
      class="h-full"
      :item="item"
      :drafts="drafts"
      narrow
      @back="emit('close')"
      @save="emit('save')"
    />
  </dialog>
</template>
