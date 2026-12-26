<script setup lang="ts">
import {
  AlertTriangle,
  Check,
  Clock3,
  LoaderCircle,
  Minus,
  X,
} from '@lucide/vue'

export type SyncIconState =
  | 'succeeded'
  | 'failed'
  | 'attention'
  | 'running'
  | 'pending'
  | 'empty'

const props = defineProps<{ state: SyncIconState; label?: string }>()

const ICONS = {
  succeeded: { icon: Check, color: 'text-accent', label: 'Réussie' },
  failed: { icon: X, color: 'text-primary', label: 'Échec' },
  attention: {
    icon: AlertTriangle,
    color: 'text-amber-800',
    label: 'À regarder',
  },
  running: {
    icon: LoaderCircle,
    color: 'motion-safe:animate-spin',
    label: 'En cours',
  },
  pending: { icon: Clock3, color: 'text-muted', label: 'En attente' },
  empty: { icon: Minus, color: 'text-muted', label: 'Jamais exécutée' },
} as const
const shown = computed(() => ICONS[props.state])
</script>

<template>
  <component
    :is="shown.icon"
    :size="15"
    stroke-width="2.25"
    class="shrink-0"
    :class="shown.color"
    role="img"
    :aria-label="label ?? shown.label"
  />
</template>
