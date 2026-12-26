<script setup lang="ts">
const props = defineProps<{
  code: string
  /** Names the block, for assistive technology. */
  label: string
}>()

const state = ref<'idle' | 'copied' | 'error'>('idle')
let reset: ReturnType<typeof setTimeout> | undefined

async function copy() {
  clearTimeout(reset)
  try {
    await navigator.clipboard.writeText(props.code)
    state.value = 'copied'
  } catch {
    state.value = 'error'
  }
  reset = setTimeout(() => {
    state.value = 'idle'
  }, 2000)
}

watch(
  () => props.code,
  () => {
    state.value = 'idle'
  },
)
onBeforeUnmount(() => clearTimeout(reset))
</script>

<template>
  <div class="relative bg-ink text-white">
    <pre
      class="overflow-x-auto p-4 pt-14 font-mono text-[13px] leading-relaxed sm:pt-4 sm:pr-28"
      tabindex="0"
      role="region"
      :aria-label="label"
    ><code>{{ code }}</code></pre>
    <button
      type="button"
      class="absolute top-2 right-2 min-h-9 border border-line-hover bg-ink px-3 font-mono text-[11px] font-bold transition-colors hover:bg-white hover:text-ink"
      :aria-label="`Copier : ${label}`"
      @click="copy"
    >
      {{
        state === 'copied' ? 'Copié' : state === 'error' ? 'Échec' : 'Copier'
      }}
    </button>
    <span class="sr-only" role="status">{{
      state === 'copied'
        ? 'Copié'
        : state === 'error'
          ? 'La copie a échoué : sélectionnez le texte.'
          : ''
    }}</span>
  </div>
</template>
