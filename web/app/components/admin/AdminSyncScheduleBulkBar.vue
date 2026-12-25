<script setup lang="ts">
import { ChevronsLeftRight, Trash2, X } from '@lucide/vue'

// Takes the place of the filters while rows are selected.
defineProps<{ count: number; saving: boolean }>()
const emit = defineEmits<{
  enable: [enabled: boolean]
  shift: [minutes: number]
  space: []
  remove: []
  clear: []
}>()
const button =
  'editorial-button-outline lg:h-9 lg:min-h-0 lg:px-3 lg:py-0 whitespace-nowrap'
</script>

<template>
  <div
    class="flex flex-wrap gap-2 lg:gap-x-4"
    role="toolbar"
    aria-label="Planifications sélectionnées"
  >
    <p
      class="flex h-11 items-center border-2 border-ink bg-highlight px-3 font-mono text-xs font-bold lg:h-9"
      role="status"
    >
      {{ count }} sélectionnée{{ count > 1 ? 's' : '' }}
    </p>
    <button
      type="button"
      :class="button"
      :disabled="saving"
      @click="emit('enable', true)"
    >
      Activer
    </button>
    <button
      type="button"
      :class="button"
      :disabled="saving"
      @click="emit('enable', false)"
    >
      Désactiver
    </button>
    <span class="flex">
      <button
        type="button"
        :class="button"
        :disabled="saving"
        aria-label="Avancer de 5 minutes"
        @click="emit('shift', -5)"
      >
        −5 min
      </button>
      <button
        type="button"
        class="-ml-0.5"
        :class="button"
        :disabled="saving"
        aria-label="Retarder de 5 minutes"
        @click="emit('shift', 5)"
      >
        +5 min
      </button>
    </span>
    <button
      type="button"
      :class="button"
      :disabled="saving || count < 2"
      @click="emit('space')"
    >
      <ChevronsLeftRight :size="16" aria-hidden="true" />
      Espacer de 5 min
    </button>
    <button
      type="button"
      class="editorial-button-danger lg:h-9 lg:min-h-0 lg:px-3 lg:py-0"
      :disabled="saving"
      @click="emit('remove')"
    >
      <Trash2 :size="16" aria-hidden="true" />
      Supprimer
    </button>
    <button
      type="button"
      class="lg:ml-auto"
      :class="button"
      @click="emit('clear')"
    >
      <X :size="16" aria-hidden="true" />
      Désélectionner
    </button>
  </div>
</template>
