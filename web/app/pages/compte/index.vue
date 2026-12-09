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
// The session names the photo revision; the preview fetches it privately.
const avatarPath = computed(() => profile.value?.avatar_url ?? null)
const {
  image: avatarImage,
  error: avatarError,
  failed: avatarFailed,
} = useAccountAvatarPreview(avatarPath)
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
  <AccountShell
    title="Mon compte"
    hide-explore
    account-area
    hide-navigation
    bare-on-phone
  >
    <nav v-if="complete" aria-label="Rubriques du compte">
      <ul class="grid sm:grid-cols-2 sm:gap-4 lg:grid-cols-6">
        <li class="hub-profile group">
          <span class="hub-avatar" aria-hidden="true">
            <img
              v-if="avatarImage"
              :src="avatarImage"
              alt=""
              width="48"
              height="48"
              class="size-full object-cover"
              @error="avatarFailed"
            >
            <template v-else-if="!avatarPath || avatarError">{{
              profile?.username?.charAt(0).toUpperCase()
            }}</template>
          </span>
          <div class="min-w-0">
            <p class="account-heading [overflow-wrap:anywhere]">
              {{ profile?.username }}
            </p>
            <p
              class="mt-1 flex flex-wrap items-center gap-x-3 gap-y-2 text-sm text-muted"
            >
              <span class="[overflow-wrap:anywhere] max-sm:truncate">{{
                profile?.email
              }}</span>
              <span
                v-for="method in signInMethods"
                :key="method"
                class="border-2 border-ink bg-surface px-1.5 font-mono text-[0.65rem] font-bold uppercase leading-5 tracking-[0.06em] text-ink max-sm:hidden"
                >{{
                  method
                }}</span
              >
            </p>
          </div>
          <NuxtLink
            to="/compte/parametres"
            :prefetch="false"
            class="hub-settings"
          >
            <Settings
              :size="16"
              class="shrink-0 max-sm:size-5"
              aria-hidden="true"
            />
            <span class="max-sm:sr-only">Paramètres</span>
            <ChevronRight
              :size="20"
              class="shrink-0 sm:hidden"
              aria-hidden="true"
            />
          </NuxtLink>
        </li>
        <li class="hub-card group lg:col-span-2">
          <NuxtLink to="/compte/watchlist" :prefetch="false" class="hub-link">
            <WatchlistIcon :size="20" class="shrink-0" />
            <span class="hub-title">Watchlist</span>
            <ChevronRight
              :size="20"
              class="ml-auto shrink-0"
              aria-hidden="true"
            />
          </NuxtLink>
          <p v-if="watchlistCount !== null" class="hub-count">
            <span class="hub-figure text-ink">{{ watchlistCount }}</span>
            <span class="max-sm:sr-only">{{
              filmCountLabel(watchlistCount)
            }}</span>
          </p>
          <span v-else-if="watchlistPending" class="hub-skeleton" />
          <div class="hub-summary">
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
            <Eye :size="20" class="shrink-0" aria-hidden="true" />
            <span class="hub-title">Films vus</span>
            <ChevronRight
              :size="20"
              class="ml-auto shrink-0"
              aria-hidden="true"
            />
          </NuxtLink>
          <p v-if="watchedCount !== null" class="hub-count">
            <span class="hub-figure text-ink">{{ watchedCount }}</span>
            <span class="max-sm:sr-only">{{
              filmCountLabel(watchedCount)
            }}</span>
          </p>
          <span v-else-if="watchedPending" class="hub-skeleton" />
          <div class="hub-summary">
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
            <CalendarDays :size="20" class="shrink-0" aria-hidden="true" />
            <span class="hub-title">Mon Planning</span>
            <ChevronRight
              :size="20"
              class="ml-auto shrink-0"
              aria-hidden="true"
            />
          </NuxtLink>
          <div class="hub-summary">
            <template v-if="nextShowtime">
              <p
                class="font-mono text-[0.68rem] font-extrabold uppercase tracking-[0.1em] text-muted max-sm:sr-only"
              >
                Prochaine séance
              </p>
              <p class="hub-headline sm:mt-1">{{ nextShowtime.when }}</p>
              <p class="hub-note">
                {{ nextShowtime.title }} · {{ nextShowtime.theater
                }}<span v-if="nextShowtime.unlisted" class="text-primary">
                  · déprogrammée</span
                >
              </p>
              <p v-if="nextShowtime.others" class="hub-note max-sm:sr-only">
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
            <Activity :size="20" class="shrink-0" aria-hidden="true" />
            <span class="hub-title"
              >Activité<ActivityNotificationDot v-if="hasNewActivity" /></span
            >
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
            <Bell :size="20" class="shrink-0" aria-hidden="true" />
            <span class="hub-title">Notifications</span>
            <ChevronRight
              :size="20"
              class="ml-auto shrink-0"
              aria-hidden="true"
            />
          </NuxtLink>
          <p v-if="unreadCount" class="hub-count">
            <span class="hub-figure text-primary">{{
              unreadBadge(unreadCount)
            }}</span>
            <span class="max-sm:sr-only">{{ unreadLabel(unreadCount) }}</span>
          </p>
          <div class="hub-summary">
            <p v-if="!unreadCount && notificationsKnown" class="hub-headline">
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

/* Phones list the sections as dense rows (title, one-line summary, count on
   the right) so every entry fits on one screen; from `sm` each section is a
   card. The title link stretches over its row or card, so summaries stay
   outside the link name and the whole block remains one target. */
.hub-profile {
  @apply relative col-span-full mb-4 flex min-w-0 items-center gap-3 border-2 border-ink bg-surface p-3 shadow-[3px_3px_0_#27272a] max-sm:active:bg-subtle max-sm:has-[a:focus-visible]:outline-3 max-sm:has-[a:focus-visible]:outline-offset-3 max-sm:has-[a:focus-visible]:outline-ink sm:mb-3 sm:flex-wrap sm:gap-x-6 sm:gap-y-4 sm:border-0 sm:bg-transparent sm:p-0 sm:shadow-none;
}

.hub-avatar {
  @apply grid size-12 shrink-0 place-items-center overflow-hidden border-2 border-ink bg-highlight [font-family:'Noto_Sans_Variable',sans-serif] text-xl font-black sm:hidden;
}

/* On phones the profile card is the settings link; from `sm` it is a button. */
.hub-settings {
  @apply ml-auto flex shrink-0 items-center gap-0.5 after:absolute after:inset-0 max-sm:focus-visible:outline-none! sm:min-h-12 sm:justify-center sm:gap-2 sm:border-2 sm:border-ink sm:bg-surface sm:px-4 sm:py-3 sm:font-mono sm:text-[0.72rem] sm:font-extrabold sm:uppercase sm:leading-relaxed sm:tracking-[0.06em] sm:transition-colors sm:after:hidden sm:hover:bg-highlight;
}

.hub-card {
  @apply relative grid min-h-16 min-w-0 grid-cols-[minmax(0,1fr)_auto_1.875rem] grid-rows-[1.5rem_auto] content-center gap-y-0.5 border-x-2 border-t border-ink border-t-line bg-surface px-3 py-2.5 transition last:border-b-2 active:bg-subtle has-[a:focus-visible]:outline-3 has-[a:focus-visible]:-outline-offset-3 has-[a:focus-visible]:outline-ink sm:min-h-40 sm:grid-cols-1 sm:grid-rows-[auto_1fr_auto] sm:content-normal sm:gap-y-0 sm:border-2 sm:border-ink sm:p-5 sm:active:bg-surface sm:has-[a:focus-visible]:outline-offset-3 sm:hover:shadow-[4px_4px_0_#27272a] sm:motion-safe:hover:-translate-x-0.5 sm:motion-safe:hover:-translate-y-0.5;
}

.hub-profile + .hub-card {
  @apply max-sm:border-t-2 max-sm:border-t-ink;
}

/* Grid lines are explicit: on phones the link spans the count and summary
   cells, which auto-placement would push below it. */
.hub-link {
  @apply col-span-full row-[1/span_2] flex items-center gap-3 font-semibold after:absolute after:inset-0 group-hover:text-primary focus-visible:outline-none! focus-visible:ring-0! focus-visible:ring-offset-0! sm:row-[1] sm:min-h-12 sm:text-lg;
}

.hub-title {
  @apply flex min-w-0 items-center gap-3 self-start leading-6 sm:self-auto sm:leading-[inherit];
}

/* The count, or its placeholder, sits right of a row and above a card's note. */
.hub-count,
.hub-card > .hub-skeleton {
  @apply col-[2] row-[1/span_2] ml-3 self-center sm:col-[1] sm:row-[2] sm:ml-0 sm:self-end;
}

.hub-count {
  @apply flex items-baseline gap-2 text-sm font-semibold text-muted sm:pt-3;
}

.hub-figure {
  @apply [font-family:'Noto_Sans_Variable',sans-serif] text-2xl font-black leading-none tracking-[-0.05em] sm:text-4xl;
}

/* A row's summary is one truncated line under the title. */
.hub-summary {
  @apply col-[1] row-[2] min-w-0 truncate pl-8 text-[0.8125rem] sm:row-[3] sm:overflow-visible sm:whitespace-normal sm:pl-0 sm:pt-3 sm:text-base;
}

.hub-count + .hub-summary,
.hub-card > .hub-skeleton + .hub-summary {
  @apply sm:pt-0;
}

.hub-headline {
  @apply inline font-bold sm:block sm:[font-family:'Noto_Sans_Variable',sans-serif] sm:text-xl sm:font-black sm:leading-tight sm:tracking-[-0.04em];
}

.hub-note {
  @apply inline text-muted sm:mt-2 sm:block sm:text-sm sm:leading-relaxed sm:[overflow-wrap:anywhere];
}

.hub-headline + .hub-note {
  @apply max-sm:before:content-['_·_'];
}

.hub-skeleton {
  @apply block bg-ink/10 motion-safe:animate-pulse;
}

.hub-card > .hub-skeleton {
  @apply h-6 w-8 sm:mt-3 sm:h-9 sm:w-16;
}

.hub-summary .hub-skeleton {
  @apply inline-block h-3 w-32 align-middle sm:block sm:h-9 sm:w-16;
}
</style>
