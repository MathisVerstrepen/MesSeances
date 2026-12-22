<script setup lang="ts">
import {
  CalendarRange,
  Clapperboard,
  Film,
  MapPin,
  Search,
  UserRound,
} from '@lucide/vue'
import { accountDestination } from '~/utils/accountState'
import { isAccountPage } from '~~/shared/accountPrivacy'

const route = useRoute()
const { session: accountSession } = useAccountSession()
const accountHref = computed(() =>
  accountSession.value
    ? accountDestination(accountSession.value)
    : '/connexion',
)
function onAccountLinkClick() {
  measureAccountPrompt('entete', accountSession.value)
}
const {
  favoriteTheaters,
  favoriteTheaterIds,
  isInitialized,
  isLoading,
  initialize,
} = useCinemaPreferences()

const links = [
  { to: '/planning', label: 'Planning', icon: CalendarRange },
  {
    to: '/recherche',
    label: 'Trouver une séance',
    mobileLabel: 'Séances',
    icon: Search,
  },
  { to: '/films', label: 'Films', icon: Film },
]

const hasCompactPageControls = computed(
  () =>
    route.path.startsWith('/film/') ||
    route.path.startsWith('/cinema/') ||
    route.path.startsWith('/ville/') ||
    route.path === '/recherche' ||
    route.path === '/planning' ||
    route.path === '/films',
)

const mobileFavoriteSummary = computed(() => {
  if (!isInitialized.value && isLoading.value) return 'Chargement…'

  const count = favoriteTheaterIds.value.length
  if (count === 0 && isInitialized.value) return 'Tous les cinémas'
  return `${count} cinéma${count === 1 ? '' : 's'}`
})

const favoriteSummary = computed(() => {
  if (!isInitialized.value && isLoading.value) return 'Chargement…'

  const count = favoriteTheaterIds.value.length
  const cityLabels = new Map<string, string>()
  for (const theater of favoriteTheaters.value) {
    if (!cityLabels.has(theater.city_slug))
      cityLabels.set(theater.city_slug, theater.city)
  }
  const cities = [...cityLabels.values()]
  if (count === 0)
    return isInitialized.value ? 'Tous les cinémas' : 'Mes cinémas'
  if (cities.length === 1) return `${cities[0]} · ${count}`
  return `${count} cinémas · ${cities.length} villes`
})

function isActive(to: string) {
  if (to === '/films')
    return (
      route.path === '/films' ||
      route.path === '/films/prochainement' ||
      route.path.startsWith('/film/')
    )
  if (to === '/compte') return isAccountPage(route.path)
  return route.path === to
}

onMounted(() => {
  void initialize()
})
</script>

<template>
  <header
    id="app-header"
    class="top-0 z-30 border-b-2 border-ink bg-[#f8f7f2]/95 backdrop-blur-sm"
    :class="hasCompactPageControls ? 'relative lg:sticky' : 'sticky'"
  >
    <!-- Google only honours data-nosnippet on div, span and section. -->
    <div
      data-nosnippet
      class="mx-auto flex min-h-16 max-w-[1440px] flex-wrap items-center px-4 sm:px-6 lg:min-h-[4.5rem] lg:flex-nowrap lg:px-10"
    >
      <NuxtLink
        to="/"
        class="brand-link flex h-16 shrink-0 items-center gap-2.5 font-black tracking-[-0.04em] text-ink lg:h-[4.5rem]"
        aria-label="MesSeances, accueil"
      >
        <span
          class="grid size-9 rotate-[-2deg] place-items-center rounded-[3px] border-2 border-ink bg-[#ffcf3f] shadow-[3px_3px_0_#27272a]"
        >
          <Clapperboard :size="19" stroke-width="2.5" aria-hidden="true" />
        </span>
        <span class="text-lg"
          >MesSeances<span class="text-primary">.</span></span
        >
      </NuxtLink>

      <NuxtLink
        to="/cinemas"
        class="order-2 ml-auto flex shrink-0 items-center gap-1.5 font-mono text-[10px] font-bold uppercase tracking-[0.08em] text-ink transition-colors hover:text-primary sm:min-w-0 sm:shrink lg:order-none lg:ml-6"
        :class="route.path === '/cinemas' || route.path.startsWith('/cinema/') || route.path.startsWith('/ville/') ? 'text-primary' : undefined"
        :aria-current="route.path === '/cinemas' || route.path.startsWith('/cinema/') || route.path.startsWith('/ville/') ? 'page' : undefined"
        :aria-label="`Gérer mes cinémas, ${favoriteSummary}`"
      >
        <MapPin
          :size="15"
          class="shrink-0 text-primary"
          stroke-width="2.5"
          aria-hidden="true"
        />
        <span class="whitespace-nowrap sm:hidden">{{
          mobileFavoriteSummary
        }}</span>
        <span class="hidden max-w-44 truncate sm:inline">{{
          favoriteSummary
        }}</span>
      </NuxtLink>

      <nav
        aria-label="Navigation principale"
        class="order-3 -mx-4 grid w-[calc(100%+2rem)] grid-cols-4 border-t-2 border-ink sm:-mx-6 sm:w-[calc(100%+3rem)] lg:order-none lg:ml-auto lg:flex lg:w-auto lg:border-t-0"
      >
        <NuxtLink
          v-for="link in links"
          :key="link.to"
          :to="link.to"
          class="nav-link relative flex min-h-14 flex-col items-center justify-center gap-0.5 border-r border-ink/20 px-1 text-center text-[10px] font-extrabold uppercase leading-tight tracking-[-0.01em] transition-colors last:border-r-0 sm:px-3 lg:min-h-[4.5rem] lg:flex-row lg:gap-2 lg:border-r-0 lg:px-4 lg:text-xs lg:aria-[current=page]:after:absolute lg:aria-[current=page]:after:right-4 lg:aria-[current=page]:after:bottom-[0.55rem] lg:aria-[current=page]:after:left-4 lg:aria-[current=page]:after:h-[3px] lg:aria-[current=page]:after:bg-highlight lg:aria-[current=page]:after:content-['']"
          :class="isActive(link.to) ? 'bg-ink text-white' : 'text-ink hover:bg-highlight'"
          :aria-current="isActive(link.to) ? 'page' : undefined"
          :aria-label="link.label"
        >
          <component
            :is="link.icon"
            :size="15"
            stroke-width="2.5"
            aria-hidden="true"
          />
          <template v-if="link.mobileLabel">
            <span class="sm:hidden">{{ link.mobileLabel }}</span>
            <span class="hidden sm:inline">{{ link.label }}</span>
          </template>
          <span v-else>{{ link.label }}</span>
        </NuxtLink>
        <NotificationBell variant="nav" class="hidden lg:flex" />
        <NuxtLink
          :to="accountHref"
          :prefetch="false"
          class="nav-link relative flex min-h-14 flex-col items-center justify-center gap-0.5 px-1 text-center text-[10px] font-extrabold uppercase sm:px-3 lg:min-h-[4.5rem] lg:flex-row lg:gap-2 lg:px-4 lg:text-xs lg:aria-[current=page]:after:absolute lg:aria-[current=page]:after:right-4 lg:aria-[current=page]:after:bottom-[0.55rem] lg:aria-[current=page]:after:left-4 lg:aria-[current=page]:after:h-[3px] lg:aria-[current=page]:after:bg-highlight lg:aria-[current=page]:after:content-['']"
          :class="isActive('/compte') ? 'bg-ink text-white' : 'text-ink hover:bg-highlight'"
          :aria-current="isActive('/compte') ? 'page' : undefined"
          @click="onAccountLinkClick"
        >
          <UserRound :size="15" stroke-width="2.5" aria-hidden="true" />
          <span>{{
            accountSession?.account ? 'Mon compte' : 'Connexion'
          }}</span>
        </NuxtLink>
      </nav>
      <NotificationBell class="order-2 ml-2 lg:hidden" />
    </div>
  </header>
</template>
