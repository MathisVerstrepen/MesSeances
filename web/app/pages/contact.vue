<script setup lang="ts">
import { Check, Copy } from '@lucide/vue'
import { contactEmail } from '~/utils/contactForm'
import { absoluteSiteUrl } from '~/utils/siteUrl'
import { projectRepositoryUrl } from '~/utils/socialProfiles'

const config = useRuntimeConfig()
const pageTitle = 'Contact - MesSeances'
const pageDescription =
  'Contactez MesSeances pour une question, une erreur d’horaire, un cinéma manquant ou une suggestion.'
const canonicalUrl = absoluteSiteUrl(config.public.siteUrl, '/contact')

useSeoMeta({
  title: pageTitle,
  description: pageDescription,
  robots: 'index,follow',
  ogTitle: pageTitle,
  ogDescription: pageDescription,
  ogUrl: canonicalUrl,
  ogType: 'website',
})
useHead({ link: [{ rel: 'canonical', href: canonicalUrl }] })

const copyState = ref<'idle' | 'copied' | 'error'>('idle')

async function copyEmail() {
  try {
    await navigator.clipboard.writeText(contactEmail)
    copyState.value = 'copied'
  } catch {
    copyState.value = 'error'
  }
}
</script>

<template>
  <LegalPageLayout eyebrow="Question · Erreur · Suggestion" title="Contact">
    <section
      class="legal-section border-t-0! pt-0!"
      aria-labelledby="message-heading"
    >
      <h2 id="message-heading">Écrire un message</h2>
      <ContactForm />
    </section>

    <section class="legal-section" aria-labelledby="email-heading">
      <h2 id="email-heading">Par e-mail</h2>
      <div class="mt-4 flex flex-wrap items-center gap-x-5 gap-y-3">
        <a
          :href="`mailto:${contactEmail}`"
          class="text-lg [overflow-wrap:anywhere]"
          >{{
            contactEmail
          }}</a
        >
        <button
          type="button"
          class="editorial-button-outline"
          @click="copyEmail"
        >
          <Check v-if="copyState === 'copied'" :size="16" aria-hidden="true" />
          <Copy v-else :size="16" aria-hidden="true" />
          {{ copyState === 'copied' ? 'Adresse copiée' : 'Copier l’adresse' }}
        </button>
      </div>
      <p
        role="status"
        :class="copyState === 'error' ? 'text-primary' : 'sr-only'"
      >
        <template v-if="copyState === 'copied'">Adresse copiée.</template>
        <template v-else-if="copyState === 'error'"
          >L’adresse n’a pas pu être copiée.</template
        >
      </p>
    </section>

    <section class="legal-section" aria-labelledby="booking-heading">
      <h2 id="booking-heading">Réservation ou remboursement</h2>
      <p>
        MesSeances ne vend pas de billets. Contactez directement le cinéma ou le
        site où vous avez réservé.
      </p>
    </section>

    <section class="legal-section" aria-labelledby="github-heading">
      <h2 id="github-heading">Signaler un bug</h2>
      <p>
        Vous pouvez aussi
        <a
          :href="`${projectRepositoryUrl}/issues`"
          target="_blank"
          rel="noopener noreferrer"
          aria-label="Ouvrir un ticket sur GitHub (nouvel onglet)"
          >ouvrir un ticket sur GitHub</a
        >. Il sera public : n’y mettez aucune donnée personnelle.
      </p>
    </section>
  </LegalPageLayout>
</template>
