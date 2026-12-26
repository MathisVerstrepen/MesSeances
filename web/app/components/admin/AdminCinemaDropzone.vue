<script setup lang="ts">
import { Image as ImageIcon } from '@lucide/vue'

const props = defineProps<{
  importsEnabled: boolean
  disabled: boolean
  narrow: boolean
}>()
/** Address typed or pasted. */
const link = defineModel<string>('link', { required: true })
const emit = defineEmits<{ file: [file: File]; import: [] }>()

const input = useTemplateRef<HTMLInputElement>('input')
const button = useTemplateRef<HTMLButtonElement>('button')

function choose() {
  const file = input.value?.files?.[0]
  if (input.value) input.value.value = ''
  if (file) emit('file', file)
}

function submit() {
  if (link.value && props.importsEnabled && !props.disabled) emit('import')
}

defineExpose({ focus: () => button.value?.focus() })
</script>

<template>
  <div
    class="flex min-h-72 flex-1 flex-col items-center justify-center gap-4 border-2 border-dashed border-ink bg-canvas p-4 text-center lg:p-6"
  >
    <ImageIcon :size="44" :stroke-width="1.75" aria-hidden="true" />
    <h3 class="editorial-heading text-2xl">
      {{ narrow ? 'Ajouter une photo' : 'Déposer ou coller une photo' }}
    </h3>
    <button
      ref="button"
      type="button"
      class="editorial-button"
      :disabled="disabled"
      @click="input?.click()"
    >
      Choisir un fichier
    </button>
    <input
      ref="input"
      type="file"
      class="hidden"
      accept="image/jpeg,image/png,image/webp"
      tabindex="-1"
      aria-label="Choisir un fichier"
      @change="choose"
    >
    <span class="font-mono text-[11px] font-bold text-muted">ou</span>
    <form
      class="flex w-full max-w-[620px] gap-2.5 max-sm:flex-col"
      @submit.prevent="submit"
    >
      <input
        v-model.trim="link"
        type="url"
        inputmode="url"
        class="editorial-field"
        :placeholder="importsEnabled ? 'Lien HTTPS de l’image' : 'Import par lien indisponible'"
        aria-label="Lien HTTPS de l’image"
        autocomplete="off"
        spellcheck="false"
        maxlength="2048"
        :disabled="disabled || !importsEnabled"
      >
      <button
        type="submit"
        class="editorial-button-outline shrink-0"
        :disabled="disabled || !importsEnabled || !link"
      >
        Importer
      </button>
    </form>
  </div>
</template>
