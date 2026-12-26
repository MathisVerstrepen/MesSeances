<script setup lang="ts">
// Last question before a batch is sent. Enter confirms: the button has the
// focus as soon as the question is asked.
const props = defineProps<{ question: string }>()
const emit = defineEmits<{ confirm: []; cancel: [] }>()
const confirmButton = useTemplateRef<HTMLButtonElement>('confirmButton')

onMounted(() => confirmButton.value?.focus({ preventScroll: true }))
</script>

<template>
  <div
    class="flex items-center gap-2 border-t-2 border-ink bg-[#e3eae1] px-3.5 py-[9px] min-[100rem]:px-5 min-[100rem]:py-[11px]"
    role="group"
    aria-label="Confirmation"
    @keydown.enter="$event.repeat && $event.preventDefault()"
  >
    <p class="mr-auto text-sm font-bold" role="status">{{ props.question }}</p>
    <button
      ref="confirmButton"
      type="button"
      class="editorial-button-danger px-3 min-[100rem]:px-4"
      @click="emit('confirm')"
    >
      Confirmer
      <AdminTmdbKey label="↵" />
    </button>
    <button
      type="button"
      class="editorial-button-outline px-3 min-[100rem]:px-4"
      @click="emit('cancel')"
    >
      Annuler
    </button>
  </div>
</template>
