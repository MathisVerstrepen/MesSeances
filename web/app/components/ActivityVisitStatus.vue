<script setup lang="ts">
// shared: the page shares its reading state with cinema pages or the account feed.
const props = defineProps<{ failed: boolean; shared?: 'account' | 'theater' }>()
defineEmits<{ retry: [] }>()
const visited = computed(() =>
  props.shared === 'account'
    ? 'cette page ou de la page de son cinéma'
    : props.shared === 'theater'
      ? 'cette page ou de votre page Activité'
      : 'cette page',
)
</script>

<template>
  <p v-if="failed" role="status" class="mt-6 max-w-prose text-sm text-muted">
    Impossible de mémoriser votre visite.
    <button
      type="button"
      class="min-h-11 font-bold underline underline-offset-4"
      @click="$emit('retry')"
    >
      Réessayer
    </button>
  </p>
  <p v-else class="mt-6 max-w-prose text-sm text-muted">
    « Nouveau » indique une activité ajoutée depuis votre dernière visite de
    {{ visited }}.
  </p>
</template>
