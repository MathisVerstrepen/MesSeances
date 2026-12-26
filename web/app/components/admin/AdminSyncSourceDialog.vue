<script setup lang="ts">
import { Power, PowerOff } from '@lucide/vue'
import { useModalDialog } from '~/composables/useModalDialog'
import {
  isTypedCount,
  needsTypedCount,
  type AdminSyncSourceImpact,
} from '~/utils/adminSyncSourceActions'
import { countLabel, formatCount } from '~/utils/adminTmdbReview'

const props = defineProps<{
  /** Cinemas that change, whatever else was selected. */
  impact: AdminSyncSourceImpact
  /** Name of the cinema when there is only one. */
  name: string
  enabled: boolean
  /** Syncs launched afterwards. */
  launches: number
}>()
const emit = defineEmits<{ cancel: []; confirm: [] }>()
const dialog = ref<HTMLDialogElement | null>(null)
const { keepFocusWithin } = useModalDialog(dialog)

const typed = ref('')
const typing = computed(() => needsTypedCount(props.impact.count))
const ready = computed(
  () => !typing.value || isTypedCount(typed.value, props.impact.count),
)
const verb = computed(() => (props.enabled ? 'Activer' : 'Désactiver'))
const subject = computed(() =>
  props.impact.count === 1
    ? props.name
    : countLabel(props.impact.count, 'cinéma'),
)
const emptied = computed(() =>
  props.enabled ? [] : props.impact.connectors.filter((item) => item.emptied),
)
/** Connectors whose next sync removes the disabled cinemas. */
const updated = computed(
  () => !props.enabled && emptied.value.length < props.impact.connectors.length,
)
const action = computed(() => {
  if (props.impact.count > 1) return `${verb.value} ${subject.value}`
  return props.launches ? `${verb.value} et relancer` : verb.value
})

function confirm() {
  if (ready.value) emit('confirm')
}
</script>

<template>
  <dialog
    ref="dialog"
    class="m-auto max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] max-w-[560px] overflow-y-auto border-2 border-ink bg-surface text-ink shadow-[8px_8px_0_#27272a] backdrop:bg-ink/45"
    aria-labelledby="sync-source-dialog-title"
    @keydown="keepFocusWithin"
    @cancel.prevent="emit('cancel')"
  >
    <form @submit.prevent="confirm">
      <header
        class="border-b-2 border-ink px-5 py-3.5"
        :class="enabled ? 'bg-highlight' : 'bg-primary-soft'"
      >
        <h2
          id="sync-source-dialog-title"
          class="editorial-heading text-[21px] [overflow-wrap:anywhere]"
          :class="{ 'text-primary': !enabled }"
        >
          {{ verb }}
          {{ subject }}
          ?
        </h2>
      </header>
      <div class="grid gap-3.5 px-5 py-[18px] text-sm">
        <div class="flex flex-wrap gap-x-7 gap-y-2 font-mono text-xs">
          <p v-if="impact.count > 1">
            <b class="block editorial-heading text-[26px] leading-none">{{
              formatCount(impact.count)
            }}</b>
            cinémas
          </p>
          <p v-if="!enabled">
            <b class="block editorial-heading text-[26px] leading-none">{{
              formatCount(impact.upcoming)
            }}</b>
            séance{{ impact.upcoming > 1 ? 's' : '' }}
            à venir
          </p>
          <p v-if="launches && enabled">
            <b class="block editorial-heading text-[26px] leading-none">{{
              launches
            }}</b>
            synchronisation{{ launches > 1 ? 's' : '' }}
          </p>
        </div>
        <p v-for="item in emptied" :key="item.provider">
          {{ item.label }} n’aura plus aucun cinéma actif. Ses séances resteront
          publiées, sans mise à jour.
        </p>
        <p v-if="updated">
          {{
            impact.upcoming > 1
              ? 'Ces séances seront retirées'
              : impact.count > 1
                ? 'Ces cinémas seront retirés'
                : 'Ce cinéma sera retiré'
          }}
          {{
            launches
              ? 'dès cette synchronisation.'
              : 'à la prochaine synchronisation.'
          }}
        </p>
        <label
          v-if="typing"
          class="grid justify-items-start gap-[7px] font-mono text-xs font-bold"
        >
          Saisir {{ impact.count }} pour confirmer
          <input
            v-model="typed"
            type="text"
            inputmode="numeric"
            autocomplete="off"
            autofocus
            class="h-11 w-40 border-2 border-ink bg-surface px-3 text-base"
          >
        </label>
      </div>
      <footer
        class="flex flex-wrap justify-end gap-3 border-t-2 border-ink px-5 py-3.5"
      >
        <button
          type="button"
          class="editorial-button-outline"
          @click="emit('cancel')"
        >
          Annuler
        </button>
        <button
          type="submit"
          :class="
            enabled
              ? 'editorial-button'
              : 'editorial-button-danger bg-primary text-white enabled:hover:bg-primary-hover'
          "
          :disabled="!ready"
        >
          <Power v-if="enabled" :size="16" aria-hidden="true" />
          <PowerOff v-else :size="16" aria-hidden="true" />
          {{ action }}
        </button>
      </footer>
    </form>
  </dialog>
</template>
