<script setup lang="ts">
import type { ApiTextBlock } from '~/utils/apiText'

defineProps<{ blocks: readonly ApiTextBlock[] }>()
</script>

<template>
  <div class="max-w-[46em] space-y-3">
    <template v-for="(block, index) in blocks" :key="index">
      <ul v-if="block.kind === 'list'" class="list-[square] space-y-2 pl-5">
        <li v-for="(item, position) in block.items" :key="position">
          <ApiText :parts="item" />
        </li>
      </ul>
      <p v-else><ApiText :parts="block.parts" /></p>
    </template>
  </div>
</template>
