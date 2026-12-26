<script setup lang="ts">
import { absoluteSiteUrl } from '~/utils/siteUrl'

const config = useRuntimeConfig()
const canonicalUrl = absoluteSiteUrl(config.public.siteUrl, '/agents')
// Absolute, copyable examples; braces stay readable as URL templates.
const site = absoluteSiteUrl(config.public.siteUrl, '/').replace(/\/$/, '')

const pages = [
  {
    path: '/ville/{slug}',
    label: 'Séances d’une ville',
    description:
      'Les films et leurs séances par cinéma, sur sept jours. Paramètre date (AAAA-MM-JJ) pour une seule journée. La version Markdown donne une journée, cinéma par cinéma (paramètres date et page).',
  },
  {
    path: '/cinema/{slug}',
    label: 'Fiche cinéma',
    description: 'Séances d’un cinéma pour une date. Paramètre date.',
  },
  {
    path: '/film/{slug}',
    label: 'Fiche film',
    description:
      'Séances d’un film dans toute la France. Paramètres date, language, format.',
  },
  {
    path: '/recherche',
    label: 'Recherche par créneau',
    description:
      'Séances qui tiennent dans un créneau : theaters, date, start_after, finish_before (HH:MM).',
  },
]

useSeoMeta({
  title: 'Guide pour agents IA - MesSeances',
  description:
    'Comment un agent IA peut lire les séances de MesSeances : pages par ville, versions Markdown, llms.txt et API JSON publique.',
  robots: 'index,follow',
})
useHead({ link: [{ rel: 'canonical', href: canonicalUrl }] })
</script>

<template>
  <LegalPageLayout eyebrow="Développeurs" title="Agents IA">
    <section class="legal-section" aria-labelledby="agents-start-heading">
      <h2 id="agents-start-heading">Par où commencer</h2>
      <p>
        MesSeances publie les horaires des séances de cinéma en France, grandes
        chaînes et cinémas indépendants. Toutes les données sont publiques et en
        lecture seule, sans compte. Pour une question comme « les séances à
        Lille cet après-midi », ouvrez la page de la ville :
        <a :href="`${site}/ville/lille`">{{ site }}/ville/lille</a>, ou sa
        version texte
        <a :href="`${site}/ville/lille.md`">{{ site }}/ville/lille.md</a>.
      </p>
      <p>
        Le même guide existe en texte brut pour les agents :
        <a :href="`${site}/llms.txt`">{{ site }}/llms.txt</a>. La liste complète
        des villes et cinémas avec leurs slugs est dans
        <a :href="`${site}/llms-full.txt`">{{ site }}/llms-full.txt</a>.
      </p>
    </section>

    <section class="legal-section" aria-labelledby="agents-pages-heading">
      <h2 id="agents-pages-heading">Pages et versions Markdown</h2>
      <p>
        Ajoutez <code>.md</code> à l’adresse d’une page ville, cinéma ou film
        pour obtenir les mêmes séances en Markdown léger, par exemple
        <a :href="`${site}/cinema/ugc-25.md`">{{ site }}/cinema/ugc-25.md</a>.
      </p>
      <dl class="legal-list">
        <div v-for="page in pages" :key="page.path">
          <dt>{{ page.label }} : <code>{{ site }}{{ page.path }}</code></dt>
          <dd>{{ page.description }}</dd>
        </div>
      </dl>
    </section>

    <section class="legal-section" aria-labelledby="agents-api-heading">
      <h2 id="agents-api-heading">API JSON publique</h2>
      <p>
        Requêtes <code>GET</code> sans authentification, réponses en JSON. Les
        routes sont décrites dans
        <a :href="`${site}/llms.txt`">llms.txt</a>
        et dans la
        <a :href="`${site}/api/v1/openapi.json`">spécification OpenAPI</a>. Les
        exemples, les conditions d’utilisation et la référence complète sont sur
        la page <NuxtLink to="/developpeurs">API publique</NuxtLink>.
      </p>
    </section>

    <section class="legal-section" aria-labelledby="agents-conventions-heading">
      <h2 id="agents-conventions-heading">Conventions</h2>
      <ul>
        <li>
          Les dates (<code>AAAA-MM-JJ</code>) et les heures (<code>HH:MM</code>)
          sont à l’heure de Paris. Les horodatages de l’API sont en UTC.
        </li>
        <li>
          Slugs : ville en minuscules sans accents (<code>lille</code>,
          <code>paris</code>), film <code v-text="'film-{n}'"></code>, cinéma
          <code v-text="'{chaîne}-{identifiant}'"></code>.
        </li>
        <li>
          Versions : <LanguageText text="VF" /> version française,
          <LanguageText text="VOF" />
          version originale française,
          <LanguageText text="VOSTFR" />
          version originale sous-titrée en français,
          <LanguageText text="VO" />
          version originale,
          <LanguageText text="VF SME" />
          sous-titres pour sourds et malentendants.
        </li>
        <li>
          Chaque séance de l’API porte un <code>booking_url</code> vers le site
          de l’exploitant. MesSeances ne vend pas de billets.
        </li>
      </ul>
    </section>
  </LegalPageLayout>
</template>
