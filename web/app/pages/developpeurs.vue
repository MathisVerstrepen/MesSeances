<script setup lang="ts">
import { apiAnnouncedChanges, apiChangelog } from '~/utils/apiChangelog'
import {
  type ApiExampleAnswer,
  apiExampleAnswer,
  apiExampleFilms,
  apiExampleFilmsQuery,
  apiExamples,
} from '~/utils/apiExamples'
import { buildApiReference } from '~/utils/apiReference'
import { apiTextParts } from '~/utils/apiText'
import { addCalendarDays, todayInParis } from '~/utils/date'
import { absoluteSiteUrl } from '~/utils/siteUrl'

const config = useRuntimeConfig()
const api = useMesSeancesApi()
const pageTitle = 'API des séances de cinéma en France - MesSeances'
const pageDescription =
  'L’API publique de MesSeances : séances, films et cinémas en France, en JSON. Gratuite, sans clé, avec exemples en curl, JavaScript et Python.'
const canonicalUrl = absoluteSiteUrl(config.public.siteUrl, '/developpeurs')
const site = absoluteSiteUrl(config.public.siteUrl, '/').replace(/\/$/, '')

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

// Only what the page shows enters its payload, not the whole API document.
const { data: reference, refresh: reloadReference } = await useAsyncData(
  'developers-reference',
  async () => {
    try {
      return buildApiReference(await api.publicApiDocument())
    } catch {
      return null
    }
  },
)

const { data: start } = await useAsyncData('developers-start', async () => {
  // Tomorrow still has all its sessions, whatever the time of the visit.
  const date = addCalendarDays(todayInParis(), 1)
  const [cities, movies] = await Promise.all([
    api.cities().catch(() => null),
    api.movies(apiExampleFilmsQuery(date)).catch(() => null),
  ])
  const examples = apiExamples(date, apiExampleFilms(movies?.items ?? []))
  let answer: ApiExampleAnswer | null = null
  try {
    answer = apiExampleAnswer(
      'city',
      await api.apiExample('city', examples[0]!.options[0]!.path),
    )
  } catch {
    // The example offers to try again.
  }
  return {
    examples,
    answer,
    theaterCount: (cities?.items ?? []).reduce(
      (total, city) => total + city.theaters.length,
      0,
    ),
  }
})

const theaters = computed(() => {
  const count = start.value?.theaterCount
  return count ? `de ${count.toLocaleString('fr-FR')} cinémas` : 'des cinémas'
})
const changelogDate = new Intl.DateTimeFormat('fr-FR', {
  dateStyle: 'long',
  timeZone: 'UTC',
})
const changelogEntry = (entry: {
  date: string
  changes: readonly string[]
}) => ({
  date: entry.date,
  label: changelogDate.format(new Date(entry.date)),
  changes: entry.changes.map(apiTextParts),
})
const announcedChanges = apiAnnouncedChanges.map(changelogEntry)
const changelog = apiChangelog.map(changelogEntry)
const citation = `<a href="${site}/ville/lille">Horaires : MesSeances</a>`
const userAgent = 'User-Agent: MonSite/1.0 (+https://monsite.fr)'
</script>

<template>
  <StaticPageLayout eyebrow="Développeurs" title="API publique">
    <template #intro>
      <p class="mt-7 max-w-[46em] text-lg leading-snug font-semibold">
        Les séances {{ theaters }} en France, en JSON. Gratuit, sans clé ni
        compte.
      </p>
      <p class="mt-6 flex flex-wrap gap-3">
        <a href="#reference" class="editorial-button">Voir la référence</a>
        <a href="#conditions" class="editorial-button-outline"
          >Conditions d’utilisation</a
        >
      </p>
    </template>

    <div
      class="mx-auto max-w-[1440px] px-4 py-8 sm:px-6 lg:px-10 lg:pt-11 lg:pb-14"
    >
      <ApiExamples
        v-if="start"
        :examples="start.examples"
        :initial="start.answer"
        :site="site"
      />
    </div>

    <div class="border-t-2 border-ink bg-canvas">
      <div
        class="mx-auto max-w-[1440px] divide-y-2 divide-ink px-4 sm:px-6 lg:px-10"
      >
        <!-- The data.gouv.fr listing links to #couverture and #conditions. -->
        <section
          id="couverture"
          class="developer-section"
          aria-labelledby="coverage-heading"
        >
          <h2 id="coverage-heading" class="developer-heading">
            Ce que couvre l’API
          </h2>
          <ul class="developer-rules min-w-0">
            <li>
              <h3>Les cinémas de France métropolitaine</h3>
              <p>
                Les grandes chaînes et la plupart des cinémas indépendants. Il
                en manque encore, surtout de petites salles : la liste à jour
                est dans <code>/cities</code>.
              </p>
            </li>
            <li>
              <h3>Les séances à venir</h3>
              <p>
                Avec la langue, le format et le lien de réservation quand le
                cinéma les publie. Ni tarifs, ni places restantes.
              </p>
            </li>
            <li>
              <h3>Trois mises à jour par jour</h3>
              <p>
                Les programmes sont relus la nuit, le matin et l’après-midi. Une
                séance ajoutée ou annulée entre deux passages apparaît au
                suivant : le site du cinéma fait foi.
              </p>
            </li>
            <li>
              <h3>Pour quels usages</h3>
              <p>
                Afficher les séances d’une ville ou d’un cinéma sur un site,
                indiquer où voir un film, ou trouver une séance qui tient dans
                un créneau.
              </p>
            </li>
          </ul>
        </section>

        <section
          id="conditions"
          class="developer-section"
          aria-labelledby="conditions-heading"
        >
          <h2 id="conditions-heading" class="developer-heading">
            Conditions d’utilisation
          </h2>
          <div class="min-w-0">
            <ul class="developer-rules">
              <li>
                <h3>Citez MesSeances avec un lien</h3>
                <p>
                  De préférence vers la page du film, du cinéma ou de la ville
                  affichée.
                </p>
                <CodeBlock
                  :code="citation"
                  label="lien vers MesSeances"
                  class="mt-3 max-w-3xl"
                />
              </li>
              <li>
                <h3>Gardez les liens de réservation</h3>
                <p>
                  Chaque séance porte un <code>booking_url</code> vers le site
                  du cinéma.
                </p>
              </li>
              <li>
                <h3>Appelez l’API depuis votre serveur, avec un cache</h3>
                <p>
                  Les appels depuis le navigateur d’un autre site sont refusés.
                  Demandez des réponses compressées et réutilisez-les au lieu
                  d’interroger l’API à chaque visite.
                </p>
                <p>
                  Pour vérifier une réponse gardée, renvoyez son
                  <code>ETag</code>
                  dans <code>If-None-Match</code> : si rien n’a changé, l’API
                  répond <code>304</code>, sans contenu.
                </p>
              </li>
              <li>
                <h3>Présentez-vous</h3>
                <p>
                  Un <code>User-Agent</code> avec le nom de votre service et un
                  moyen de vous joindre.
                </p>
                <CodeBlock
                  :code="userAgent"
                  label="en-tête User-Agent"
                  class="mt-3 max-w-3xl"
                />
              </li>
              <li>
                <h3>Respectez la limite de débit</h3>
                <p>
                  Environ 1 requête par seconde, avec une rafale de 20. Au-delà,
                  l’API répond <code>429</code> : attendez le délai indiqué par
                  <code>Retry-After</code>.
                </p>
              </li>
              <li>
                <h3>Laissez les horaires en accès libre</h3>
                <p>
                  Votre service peut être commercial, mais les films et horaires
                  doivent rester gratuits à consulter. Pas de revente ni de
                  copie en masse du catalogue.
                </p>
              </li>
              <li class="border-2! border-ink! bg-[#ffcf3f] p-4!">
                <h3>Affiches et synopsis : voyez avec TMDB</h3>
                <p>
                  Ils viennent surtout de The Movie Database. Créditez TMDB si
                  vous les affichez. Un service commercial doit obtenir son
                  accord écrit, ou ne pas les afficher.
                </p>
              </li>
            </ul>
            <details v-if="reference?.terms.length" class="mt-6">
              <summary
                class="min-h-11 cursor-pointer py-2.5 font-extrabold underline decoration-2 underline-offset-3 hover:text-primary"
              >
                Lire le texte complet
              </summary>
              <ApiTextBlocks :blocks="reference.terms" class="mt-3" />
            </details>
          </div>
        </section>

        <section
          id="reference"
          class="developer-section"
          aria-labelledby="reference-heading"
        >
          <h2 id="reference-heading" class="developer-heading">Référence</h2>
          <div class="min-w-0">
            <div class="developer-text max-w-[44em] space-y-2.5">
              <p>
                Toutes les adresses commencent par
                <code>{{ site }}/api/v1</code>
                et se lisent en
                <code>GET</code>.
              </p>
              <p>
                Les dates demandées sont à l’heure de Paris. Les horaires
                renvoyés sont en UTC : <code>17:00Z</code> donne 18h00 à Paris
                en hiver, 19h00 en été.
              </p>
            </div>
            <p class="mt-6 flex flex-wrap gap-3">
              <a
                href="/api/v1/openapi.json"
                target="_blank"
                rel="noopener"
                class="editorial-button-outline"
                >Spécification OpenAPI<span class="sr-only">
                  (nouvel onglet)</span
                ></a
              >
              <NuxtLink to="/agents" class="editorial-button-outline"
                >Guide pour agents IA</NuxtLink
              >
            </p>
            <ApiReferenceList v-if="reference" :groups="reference.groups" />
            <div
              v-else
              class="editorial-alert mt-6 flex flex-wrap items-center justify-between gap-3 p-4"
              role="alert"
            >
              <p>La référence n’a pas pu être chargée.</p>
              <button
                type="button"
                class="editorial-button-outline"
                @click="reloadReference()"
              >
                Réessayer
              </button>
            </div>
          </div>
        </section>

        <section
          id="nouveautes"
          class="developer-section"
          aria-labelledby="changelog-heading"
        >
          <h2 id="changelog-heading" class="developer-heading">Nouveautés</h2>
          <div class="min-w-0 space-y-7">
            <p>
              Un changement incompatible est annoncé ici au moins 30 jours
              avant.
            </p>
            <div
              v-for="entry in announcedChanges"
              :key="entry.date"
              class="border-2 border-ink bg-highlight p-4"
            >
              <h3 class="text-lg font-black tracking-[-0.02em]">
                À partir du
                <time :datetime="entry.date">{{ entry.label }}</time>
              </h3>
              <ul class="mt-2 max-w-[46em] list-[square] space-y-1.5 pl-5">
                <li v-for="(change, index) in entry.changes" :key="index">
                  <ApiText :parts="change" />
                </li>
              </ul>
            </div>
            <div v-for="entry in changelog" :key="entry.date">
              <h3 class="text-lg font-black tracking-[-0.02em]">
                <time :datetime="entry.date">{{ entry.label }}</time>
              </h3>
              <ul class="mt-2 max-w-[46em] list-[square] space-y-1.5 pl-5">
                <li v-for="(change, index) in entry.changes" :key="index">
                  <ApiText :parts="change" />
                </li>
              </ul>
            </div>
          </div>
        </section>
      </div>
    </div>

    <div class="border-t-2 border-ink bg-highlight">
      <div
        class="mx-auto flex max-w-[1440px] flex-wrap items-center justify-between gap-5 px-4 py-8 sm:px-6 lg:px-10"
      >
        <p class="developer-heading">
          Une question, un champ qui manque&nbsp;?
        </p>
        <NuxtLink
          to="/contact"
          class="editorial-button shadow-[3px_3px_0_white]!"
          >Nous écrire</NuxtLink
        >
      </div>
    </div>
  </StaticPageLayout>
</template>

<style scoped>
@reference "../assets/css/main.css";

.developer-section {
  @apply grid scroll-mt-32 grid-cols-1 gap-6 py-11 lg:scroll-mt-20 lg:grid-cols-[260px_minmax(0,1fr)] lg:gap-14 lg:py-16;
}

.developer-heading {
  @apply [font-family:'Noto_Sans_Variable',sans-serif] text-[clamp(1.65rem,4vw,2.35rem)] leading-[1.05] font-black tracking-[-0.045em] text-ink;
}

.developer-rules > li {
  @apply border-t border-ink/25 py-4.5 first:border-t-0 first:pt-0;
}

.developer-rules h3 {
  @apply text-lg leading-snug font-black tracking-[-0.02em];
}

.developer-rules p {
  @apply mt-1 max-w-[44em];
}

.developer-rules p code,
.developer-text code {
  @apply bg-[#f1efe8] px-1 font-mono text-[0.86em] [overflow-wrap:anywhere];
}
</style>
