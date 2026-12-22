<script setup lang="ts">
import { formatBrand, formatLabel } from '~/utils/formats'

const props = withDefaults(
  defineProps<{
    format: string
    decorative?: boolean
    logoClass?: string
    whiteLogo?: boolean
  }>(),
  {
    decorative: false,
    logoClass: '',
    whiteLogo: false,
  },
)

const brand = computed(() => formatBrand(props.format))
const label = computed(() => formatLabel(props.format))
</script>

<template>
  <span :aria-hidden="decorative ? 'true' : undefined">
    <span v-if="brand && !decorative" class="sr-only">{{ label }}</span>
    <BrandLogo
      v-if="brand"
      :brand="brand"
      decorative
      :white="whiteLogo"
      :class="logoClass"
    />
    <span v-else>{{ label }}</span>
  </span>
</template>
