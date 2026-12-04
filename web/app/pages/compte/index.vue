<script setup lang="ts">
import {
  Activity,
  Bell,
  CalendarDays,
  ChevronRight,
  Settings,
  Eye,
} from '@lucide/vue'
import { unreadBadge } from '~/utils/notifications'
import { accountDestination } from '~/utils/accountState'
import {
  filmCountLabel,
  latestTitle,
  nextShowtimeSummary,
  otherShowtimesLabel,
  signInMethodLabels,
  unreadLabel,
} from '~/utils/accountHome'

definePageMeta({ middleware: 'account-auth' })
const account = useAccountSession()
const watchlist = useWatchlist()
const watched = useWatched()
const planning = usePersonalPlanning()
const now = useShowtimeClock()
const { hasNew: hasNewActivity } = useActivityNotification()
const { unreadCount, status: notificationStatus } = useNotificationCenter()
const complete = computed(() => account.session.value?.state === 'complete')
const profile = computed(() => account.session.value?.account ?? null)
const signInMethods = computed(() =>
  profile.value ? signInMethodLabels(profile.value) : [],
)
const watchlistCount = computed(() =>
  watchlist.ready.value ? watchlist.items.value.length : null,
)
const watchlistPending = computed(
  () => watchlistCount.value === null && !watchlist.error.value,
)
const lastWatchlistTitle = computed(() =>
  latestTitle(watchlist.items.value, (item) => item.added_at),
)
const watchedCount = computed(() =>
  watched.ready.value ? watched.items.value.length : null,
)
const watchedPending = computed(
  () => watchedCount.value === null && !watched.error.value,
)
const lastWatchedTitle = computed(() =>
  latestTitle(watched.items.value, (item) => item.watched_at),
)
const planningReady = computed(() => planning.ready.value && now.value !== null)
const planningPending = computed(
  () => !planningReady.value && !planning.error.value,
)
const nextShowtime = computed(() =>
  planningReady.value
    ? nextShowtimeSummary(planning.items.value, now.value!)
    : null,
)
const notificationsKnown = computed(() => !!notificationStatus.value)
useHead({ title: 'Mon compte - MesSeances' })
onMounted(() => planning.ensure())
</script>

<template>
  <AccountShell title="Mon compte" hide-explore account-area hide-navigation>
    <nav v-if="complete" aria-label="Rubriques du compte">
      <ul class="grid gap-4 sm:grid-cols-2 lg:grid-cols-6">
        <li
          class="col-span-full mb-3 flex flex-wrap items-center gap-x-6 gap-y-4"
        >
          <div class="min-w-0">
            <p class="account-heading [overflow-wrap:anywhere]">
              {{ profile?.username }}
            </p>
            <p
              class="mt-1 flex flex-wrap items-center gap-x-3 gap-y-2 text-sm text-muted"
            >
              <span class="[overflow-wrap:anywhere]">{{ profile?.email }}</span>
              <span
                v-for="method in signInMethods"
                :key="method"
                class="border-2 border-ink bg-surface px-1.5 font-mono text-[0.65rem] font-bold uppercase leading-5 tracking-[0.06em] text-ink"
                >{{
                  method
                }}</span
              >
            </p>
          </div>
          <NuxtLink
            to="/compte/parametres"
            :prefetch="false"
            class="account-secondary hover:bg-highlight sm:ml-auto"
          >
            <Settings :size="16" class="shrink-0" aria-hidden="true" />
            Paramètres
          </NuxtLink>
        </li>
        <li class="hub-card group lg:col-span-2">
          <NuxtLink to="/compte/watchlist" :prefetch="false" class="hub-link">
            <WatchlistIcon :size="20" class="shrink-0" />Watchlist
            <ChevronRight
              :size="20"
              class="ml-auto shrink-0"
              aria-hidden="true"
            />
          </NuxtLink>
          <div class="hub-summary">
            <p v-if="watchlistCount !== null" class="hub-count">
              <span class="hub-figure text-ink">{{ watchlistCount }}</span>
              {{ filmCountLabel(watchlistCount) }}
            </p>
            <span v-else-if="watchlistPending" class="hub-skeleton" />
            <p class="hub-note">
              {{
                lastWatchlistTitle
                  ? `Dernier ajout : ${lastWatchlistTitle}`
                  : 'Les films que vous voulez voir.'
              }}
            </p>
          </div>
        </li>
        <li class="hub-card group lg:col-span-2">
          <NuxtLink to="/compte/films-vus" :prefetch="false" class="hub-link">
            <Eye :size="20" class="shrink-0" aria-hidden="true" />Films vus
            <ChevronRight
              :size="20"
              class="ml-auto shrink-0"
              aria-hidden="true"
            />
          </NuxtLink>
          <div class="hub-summary">
            <p v-if="watchedCount !== null" class="hub-count">
              <span class="hub-figure text-ink">{{ watchedCount }}</span>
              {{ filmCountLabel(watchedCount) }}
            </p>
            <span v-else-if="watchedPending" class="hub-skeleton" />
            <p class="hub-note">
              {{
                lastWatchedTitle
                  ? `Dernier vu : ${lastWatchedTitle}`
                  : 'Les films que vous avez déjà vus.'
              }}
            </p>
          </div>
        </li>
        <li class="hub-card group sm:col-span-2 lg:col-span-2">
          <NuxtLink to="/compte/planning" :prefetch="false" class="hub-link">
            <CalendarDays :size="20" class="shrink-0" aria-hidden="true" />Mon
            Planning
            <ChevronRight
              :size="20"
              class="ml-auto shrink-0"
              aria-hidden="true"
            />
          </NuxtLink>
          <div class="hub-summary">
            <template v-if="nextShowtime">
              <p
                class="font-mono text-[0.68rem] font-extrabold uppercase tracking-[0.1em] text-muted"
              >
                Prochaine séance
              </p>
              <p class="hub-headline mt-1">{{ nextShowtime.when }}</p>
              <p class="hub-note">
                {{ nextShowtime.title }} · {{ nextShowtime.theater
                }}<span v-if="nextShowtime.unlisted" class="text-primary">
                  · déprogrammée</span
                >
              </p>
              <p v-if="nextShowtime.others" class="hub-note">
                {{ otherShowtimesLabel(nextShowtime.others) }}
              </p>
            </template>
            <template v-else-if="planningReady">
              <p class="hub-headline">Aucune séance prévue</p>
              <p class="hub-note">
                Ajoutez des séances pour les retrouver ici.
              </p>
            </template>
            <span v-else-if="planningPending" class="hub-skeleton" />
            <p v-else class="hub-note">Planning indisponible pour le moment.</p>
          </div>
        </li>
        <li class="hub-card group lg:col-span-3">
          <NuxtLink
            to="/compte/activite"
            :prefetch="false"
            :aria-description="hasNewActivity ? 'Nouvelle activité disponible' : undefined"
            class="hub-link"
          >
            <Activity :size="20" class="shrink-0" aria-hidden="true" />Activité
            <ActivityNotificationDot v-if="hasNewActivity" />
            <ChevronRight
              :size="20"
              class="ml-auto shrink-0"
              aria-hidden="true"
            />
          </NuxtLink>
          <div class="hub-summary">
            <p v-if="hasNewActivity" class="hub-headline text-primary">
              Du nouveau
            </p>
            <p class="hub-note">
              {{
                hasNewActivity
                  ? 'Des programmes ont changé dans les cinémas que vous suivez.'
                  : 'Les changements de programme des cinémas que vous suivez.'
              }}
            </p>
          </div>
        </li>
        <li class="hub-card group lg:col-span-3">
          <NuxtLink
            to="/compte/notifications"
            :prefetch="false"
            :aria-description="unreadCount ? `${unreadCount} non lues` : undefined"
            class="hub-link"
          >
            <Bell :size="20" class="shrink-0" aria-hidden="true" />Notifications
            <ChevronRight
              :size="20"
              class="ml-auto shrink-0"
              aria-hidden="true"
            />
          </NuxtLink>
          <div class="hub-summary">
            <p v-if="unreadCount" class="hub-count">
              <span class="hub-figure text-primary">{{
                unreadBadge(unreadCount)
              }}</span>
              {{ unreadLabel(unreadCount) }}
            </p>
            <p v-else-if="notificationsKnown" class="hub-headline">
              Tout est lu
            </p>
            <p class="hub-note">
              Vos alertes de séances, de watchlist et de planning.
            </p>
          </div>
        </li>
      </ul>
    </nav>
    <div v-else class="space-y-4">
      <p class="text-sm">
        Votre session n’est plus active ou votre inscription reste à terminer.
      </p>
      <NuxtLink
        :to="account.session.value ? accountDestination(account.session.value) : '/connexion'"
        :prefetch="false"
        class="account-link"
        >Reprendre la connexion</NuxtLink
      >
    </div>
  </AccountShell>
</template>

<style scoped>
@reference "../../assets/css/main.css";

/* The title link stretches over its card, so the summary stays outside the
   link name and the whole card remains one target. */
.hub-card {
  @apply relative flex min-w-0 flex-col border-2 border-ink bg-surface p-4 transition hover:shadow-[4px_4px_0_#27272a] has-[a:focus-visible]:outline-3 has-[a:focus-visible]:outline-offset-3 has-[a:focus-visible]:outline-ink sm:min-h-40 sm:p-5 motion-safe:hover:-translate-x-0.5 motion-safe:hover:-translate-y-0.5;
}

.hub-link {
  @apply flex min-h-12 items-center gap-3 text-lg font-semibold after:absolute after:inset-0 group-hover:text-primary focus-visible:outline-none! focus-visible:ring-0! focus-visible:ring-offset-0!;
}

.hub-summary {
  @apply mt-auto min-w-0 pt-3;
}

.hub-count {
  @apply flex items-baseline gap-2 text-sm font-semibold text-muted;
}

.hub-figure {
  @apply [font-family:'Noto_Sans_Variable',sans-serif] text-4xl font-black leading-none tracking-[-0.05em];
}

.hub-headline {
  @apply [font-family:'Noto_Sans_Variable',sans-serif] text-xl font-black leading-tight tracking-[-0.04em];
}

.hub-note {
  @apply mt-2 text-sm leading-relaxed text-muted [overflow-wrap:anywhere];
}

.hub-skeleton {
  @apply block h-9 w-16 bg-ink/10 motion-safe:animate-pulse;
}
</style>
