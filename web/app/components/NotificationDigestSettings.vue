<script setup lang="ts">
import { Send } from '@lucide/vue'
import type { NotificationRule } from '~/types/notifications'
import { accountErrorMessage } from '~/utils/accountState'
import { notificationTestMessage } from '~/utils/notificationTest'
import {
  DIGEST_FREQUENCIES,
  notificationRuleTitle,
} from '~/utils/notifications'

const props = defineProps<{
  state: ReturnType<typeof useNotificationDigest>
  /** Alerts that feed the digest. */
  rules: readonly NotificationRule[]
}>()
const digest = props.state
const account = useAccountSession()
const api = useAccountApi()
const uid = useId()
const testing = ref(false)
const testResult = ref<{ ok: boolean; text: string } | null>(null)

const email = computed(() => account.session.value?.account?.email ?? '')
const hint = computed(
  () =>
    DIGEST_FREQUENCIES.find(
      (option) => option.value === digest.digest.value?.frequency,
    )?.hint ?? '',
)
const next = computed(() => {
  const at = digest.digest.value?.next_due_at
  if (!at) return ''
  return new Intl.DateTimeFormat('fr-FR', {
    timeZone: 'Europe/Paris',
    weekday: 'long',
    day: 'numeric',
    month: 'long',
    hour: '2-digit',
    minute: '2-digit',
  }).format(new Date(at))
})

async function sendTest() {
  const owner = account.session.value?.account?.username
  if (!owner || testing.value || account.writesBlocked.value) return
  testing.value = true
  testResult.value = null
  try {
    const value = await api.sendTestNotification({
      expected_username: owner,
      channel: 'email',
    })
    testResult.value = {
      ok: true,
      text: notificationTestMessage(value, email.value),
    }
  } catch (cause) {
    testResult.value = { ok: false, text: accountErrorMessage(cause) }
  } finally {
    testing.value = false
  }
}
</script>

<template>
  <div
    v-if="digest.digest.value?.available"
    class="space-y-5"
    :aria-busy="digest.saving.value || testing"
  >
    <p class="text-sm leading-relaxed">
      Les notifications non lues des alertes marquées e-mail, regroupées dans un
      seul message.
    </p>
    <fieldset :disabled="digest.saving.value || account.writesBlocked.value">
      <legend class="sr-only">Fréquence du résumé</legend>
      <div class="grid grid-cols-3 border-2 border-ink bg-surface">
        <label
          v-for="option in DIGEST_FREQUENCIES"
          :key="option.value"
          class="flex min-h-12 cursor-pointer items-center justify-center border-l-2 border-ink px-2 text-center text-sm font-bold first:border-l-0 hover:bg-highlight/30 has-checked:bg-ink has-checked:text-white has-disabled:cursor-not-allowed has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-ink"
        >
          <input
            type="radio"
            class="sr-only"
            :name="`${uid}-digest`"
            :value="option.value"
            :checked="digest.digest.value.frequency === option.value"
            @change="digest.save(option.value)"
          >
          {{ option.label }}
        </label>
      </div>
    </fieldset>
    <p class="text-sm text-muted">
      {{ hint
      }}<template v-if="next"> Prochain envoi possible : {{ next }}.</template>
    </p>
    <p v-if="digest.error.value" role="alert" class="account-alert">
      {{ digest.error.value }}
    </p>

    <section :aria-labelledby="`${uid}-rules`">
      <h3 :id="`${uid}-rules`" class="account-label">Alertes incluses</h3>
      <ul v-if="rules.length" class="space-y-2">
        <li
          v-for="rule in rules"
          :key="rule.id"
          class="flex items-center gap-2.5 text-sm font-semibold"
        >
          <NotificationKindIcon :kind="rule.kind" size="sm" />
          {{ notificationRuleTitle(rule) }}
        </li>
      </ul>
      <p v-else class="text-sm text-muted">
        Aucune pour l’instant : activez « Résumé par e-mail » dans une alerte.
      </p>
    </section>

    <section
      :aria-labelledby="`${uid}-test`"
      class="space-y-3 border-t-2 border-ink pt-4"
    >
      <h3 :id="`${uid}-test`" class="account-label">Tester</h3>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <p class="min-w-0 text-sm text-muted [overflow-wrap:anywhere]">
          Un aperçu du résumé avec vos dernières notifications{{
            email ? `, envoyé à ${email}` : ''
          }}.
        </p>
        <button
          type="button"
          class="account-secondary shrink-0"
          :disabled="testing || account.writesBlocked.value"
          @click="sendTest"
        >
          <Send :size="16" aria-hidden="true" />
          {{ testing ? 'Envoi…' : 'Envoyer un test' }}
        </button>
      </div>
      <p
        v-if="testResult"
        :role="testResult.ok ? 'status' : 'alert'"
        :class="testResult.ok ? undefined : 'account-alert'"
      >
        {{ testResult.text }}
      </p>
    </section>
  </div>
</template>
