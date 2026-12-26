<script setup lang="ts">
import { Send } from '@lucide/vue'
import {
  getApiErrorCode,
  getApiErrorStatus,
} from '~/composables/useMesSeancesApi'
import {
  CONTACT_MESSAGE_MAX,
  CONTACT_MESSAGE_MIN,
  contactFailureMessage,
} from '~/utils/contactForm'

const api = useMesSeancesApi()
const email = ref('')
const message = ref('')
const website = ref('')
const errorMessage = ref('')
const sentTo = ref('')
const confirmation = ref<HTMLElement>()
// Before hydration the browser would submit the form itself.
const ready = ref(false)
const busy = ref(false)
onMounted(() => {
  ready.value = true
})

async function submit() {
  if (busy.value) return
  busy.value = true
  errorMessage.value = ''
  const sender = email.value.trim()
  try {
    await api.sendContactMessage({
      email: sender,
      message: message.value,
      website: website.value,
    })
    message.value = ''
    sentTo.value = sender
    await nextTick()
    confirmation.value?.focus()
  } catch (error) {
    errorMessage.value = contactFailureMessage(
      getApiErrorStatus(error),
      getApiErrorCode(error),
    )
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div
    v-if="sentTo"
    ref="confirmation"
    tabindex="-1"
    class="mt-5 max-w-2xl border-2 border-ink bg-surface p-5 shadow-[6px_6px_0_var(--color-highlight)]"
  >
    <p class="mt-0! font-black">Message envoyé</p>
    <p class="mt-1! [overflow-wrap:anywhere]">
      La réponse arrivera à l’adresse {{ sentTo }}.
    </p>
    <button
      type="button"
      class="editorial-button-outline mt-4"
      @click="sentTo = ''"
    >
      Écrire un autre message
    </button>
  </div>
  <form
    v-else
    method="post"
    class="mt-5 max-w-2xl space-y-5"
    :aria-busy="busy"
    @submit.prevent="submit"
  >
    <div>
      <label for="contact-email" class="block font-mono text-xs font-bold"
        >Votre e-mail</label
      >
      <input
        id="contact-email"
        v-model="email"
        type="email"
        autocomplete="email"
        inputmode="email"
        autocapitalize="none"
        :spellcheck="false"
        maxlength="254"
        required
        :disabled="busy"
        class="editorial-field mt-2 text-base!"
      >
    </div>
    <div>
      <label for="contact-message" class="block font-mono text-xs font-bold"
        >Votre message</label
      >
      <textarea
        id="contact-message"
        v-model="message"
        rows="7"
        :minlength="CONTACT_MESSAGE_MIN"
        :maxlength="CONTACT_MESSAGE_MAX"
        required
        :disabled="busy"
        class="editorial-field mt-2 resize-y text-base!"
      />
    </div>
    <!-- Bots fill every field; people never see or reach this one. -->
    <div class="absolute -left-[9999px]" aria-hidden="true">
      <label for="contact-website">Ne pas remplir</label>
      <input
        id="contact-website"
        v-model="website"
        type="text"
        tabindex="-1"
        autocomplete="off"
      >
    </div>
    <p v-if="errorMessage" role="alert" class="editorial-alert px-4 py-3">
      {{ errorMessage }}
    </p>
    <button type="submit" class="editorial-button" :disabled="!ready || busy">
      <Send :size="16" aria-hidden="true" />
      {{ busy ? 'Envoi en cours…' : 'Envoyer' }}
    </button>
    <p class="text-sm text-muted">
      Votre adresse et votre message servent uniquement à vous répondre.
      <NuxtLink to="/confidentialite#contact-form-heading"
        >Confidentialité</NuxtLink
      >
    </p>
  </form>
</template>
