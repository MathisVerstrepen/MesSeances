<script setup lang="ts">
import { LoaderCircle, Search, X } from '@lucide/vue'
import type {
  DirectorSearchResult,
  NotificationDirector,
  NotificationKind,
  NotificationRuleDraft,
  NotificationScope,
} from '~/types/notifications'
import { accountErrorMessage } from '~/utils/accountState'
import {
  filterNotificationTheaters,
  isPlanningNotificationKind,
  notificationKindLabel,
  planningLeadLabel,
} from '~/utils/notifications'

const props = defineProps<{
  initial: NotificationRuleDraft
  editing: boolean
  saving: boolean
  disabled: boolean
  maxCustomTheaters: number
  followedCount: number
  preferredCount: number
  pushAvailable?: boolean
  pushDeviceCount?: number
  emailAvailable?: boolean
  digestEnabled?: boolean
  /** Kinds whose alert budget is exhausted; they cannot be created. */
  unavailableKinds?: readonly NotificationKind[]
  /** Directors that already have an alert. */
  followedDirectorIds?: readonly string[]
  /** Delays a planning reminder can use, in minutes. */
  reminderLeads?: readonly number[]
  /** Delays already used by another planning reminder. */
  usedReminderLeads?: readonly number[]
  username?: string
  theaters: readonly { id: string; name: string; city: string }[]
}>()
const emit = defineEmits<{
  submit: [rule: NotificationRuleDraft]
  cancel: []
}>()

const KINDS = [
  'cinema_activity',
  'watchlist_screening',
  'director_screening',
  'planning_reminder',
  'planning_change',
  'planning_summary',
] as const satisfies readonly NotificationKind[]
const KIND_DESCRIPTIONS = {
  cinema_activity: 'Chaque nouveau film programmé dans les cinémas choisis.',
  watchlist_screening:
    'La première séance d’un film de votre watchlist dans les cinémas choisis.',
  director_screening:
    'Un film du réalisateur choisi arrive ou revient à l’affiche dans les cinémas choisis : idéal pour les ressorties.',
  planning_reminder: 'Un rappel avant chaque séance de votre planning.',
  planning_change:
    'Le cinéma retire ou déplace une séance à venir de votre planning.',
  planning_summary:
    'Chaque matin à 7h30, les séances de la journée dans votre planning.',
} satisfies Record<NotificationKind, string>
const DEFAULT_LEADS = [15, 30, 60, 120, 180, 1440]
const kind = ref<NotificationKind>(props.initial.kind)
const director = ref<NotificationDirector | null>(
  props.initial.director ? { ...props.initial.director } : null,
)
const directorQuery = ref('')
const directorResults = ref<DirectorSearchResult[]>([])
const directorSearching = ref(false)
const directorSearchError = ref('')
const directorSearched = ref('')
const api = useAccountApi()
let directorRequest = 0

async function searchDirectors() {
  const query = directorQuery.value.trim()
  if (query.length < 2 || !props.username) return
  const current = ++directorRequest
  directorSearching.value = true
  directorSearchError.value = ''
  try {
    const result = await api.searchNotificationDirectors({
      expected_username: props.username,
      query,
    })
    if (current !== directorRequest) return
    directorResults.value = result.directors
    directorSearched.value = query
  } catch (cause) {
    if (current !== directorRequest) return
    directorResults.value = []
    directorSearchError.value = accountErrorMessage(cause)
  } finally {
    if (current === directorRequest) directorSearching.value = false
  }
}

function chooseDirector(result: DirectorSearchResult) {
  formError.value = ''
  director.value = { id: result.id, name: result.name }
  directorResults.value = []
  directorQuery.value = ''
  directorSearched.value = ''
}

const directorAlreadyFollowed = computed(
  () =>
    !props.editing &&
    !!director.value &&
    !!props.followedDirectorIds?.includes(director.value.id),
)
const scope = ref<NotificationScope>(
  props.initial.theater_scope === 'none'
    ? 'followed'
    : props.initial.theater_scope,
)
const planningKind = computed(() => isPlanningNotificationKind(kind.value))
const leads = computed(() => props.reminderLeads ?? DEFAULT_LEADS)
const leadMinutes = ref<number>(
  props.initial.lead_minutes ??
    leads.value.find(
      (value) => value === 60 && !props.usedReminderLeads?.includes(value),
    ) ??
    leads.value.find((value) => !props.usedReminderLeads?.includes(value)) ??
    60,
)
const custom = ref<string[]>([...props.initial.theater_ids])
const includeReturns = ref(props.initial.include_returns)
const push = ref(props.initial.push)
const email = ref(props.initial.email)
const query = ref('')
const formError = ref('')
const uid = useId()

const byId = computed(
  () => new Map(props.theaters.map((theater) => [theater.id, theater])),
)
const results = computed(() =>
  filterNotificationTheaters(props.theaters, query.value, 20),
)
const selected = computed(() =>
  custom.value.map(
    (id) => byId.value.get(id) ?? { id, name: id, city: 'Cinéma indisponible' },
  ),
)
const customFull = computed(
  () => custom.value.length >= props.maxCustomTheaters,
)
const scopeWarning = computed(() => {
  if (planningKind.value) return ''
  if (scope.value === 'followed' && props.followedCount === 0)
    return 'Vous ne suivez encore aucun cinéma : cette alerte ne se déclenchera pas tant que vous n’en suivez pas.'
  if (scope.value === 'preferred' && props.preferredCount === 0)
    return 'Aucun cinéma n’est sélectionné : cette alerte ne se déclenchera pas tant que votre sélection est vide.'
  return ''
})

function toggleTheater(id: string, checked: boolean) {
  formError.value = ''
  if (!checked) {
    custom.value = custom.value.filter((value) => value !== id)
    return
  }
  if (custom.value.includes(id) || customFull.value) return
  custom.value = [...custom.value, id]
}

function submit() {
  if (kind.value === 'director_screening' && !director.value) {
    formError.value = 'Choisissez un réalisateur.'
    return
  }
  if (directorAlreadyFollowed.value) {
    formError.value = 'Une alerte existe déjà pour ce réalisateur.'
    return
  }
  if (
    kind.value === 'planning_reminder' &&
    props.usedReminderLeads?.includes(leadMinutes.value)
  ) {
    formError.value = 'Un rappel avec ce délai existe déjà.'
    return
  }
  if (planningKind.value) {
    emit('submit', {
      kind: kind.value,
      director: null,
      theater_scope: 'none',
      theater_ids: [],
      include_returns: false,
      enabled: props.initial.enabled,
      push: !!props.pushAvailable && push.value,
      email: !!props.emailAvailable && email.value,
      lead_minutes:
        kind.value === 'planning_reminder' ? leadMinutes.value : null,
    })
    return
  }
  if (scope.value === 'custom' && custom.value.length === 0) {
    formError.value = 'Choisissez au moins un cinéma.'
    return
  }
  emit('submit', {
    kind: kind.value,
    director: kind.value === 'director_screening' ? director.value : null,
    theater_scope: scope.value,
    theater_ids: scope.value === 'custom' ? [...custom.value] : [],
    include_returns: kind.value === 'cinema_activity' && includeReturns.value,
    enabled: props.initial.enabled,
    push: !!props.pushAvailable && push.value,
    email: !!props.emailAvailable && email.value,
  })
}
</script>

<template>
  <form
    class="space-y-6 border-2 border-ink bg-surface p-4 shadow-[4px_4px_0_#27272a] sm:p-6"
    :aria-busy="saving"
    @submit.prevent="submit"
  >
    <fieldset class="space-y-2" :disabled="editing || disabled">
      <legend class="account-label">Type d’alerte</legend>
      <label v-for="option in KINDS" :key="option" class="account-choice">
        <input
          v-model="kind"
          type="radio"
          :name="`${uid}-kind`"
          :value="option"
          :disabled="!editing && unavailableKinds?.includes(option) && kind !== option"
        >
        <span>
          {{ notificationKindLabel(option) }}
          <span class="mt-0.5 block text-xs font-normal text-muted">{{
            KIND_DESCRIPTIONS[option]
          }}</span>
          <span
            v-if="!editing && unavailableKinds?.includes(option)"
            class="mt-0.5 block text-xs font-normal text-muted"
            >Nombre maximal d’alertes de ce type atteint.</span
          >
        </span>
      </label>
      <p v-if="editing" class="text-xs text-muted">
        Le type d’une alerte existante ne peut pas être modifié.
      </p>
    </fieldset>

    <div v-if="kind === 'director_screening'" class="space-y-3">
      <p :id="`${uid}-director-label`" class="account-label">Réalisateur</p>
      <div
        v-if="director"
        class="flex flex-wrap items-center gap-3"
        :aria-labelledby="`${uid}-director-label`"
      >
        <span
          class="inline-flex min-h-11 items-center border-2 border-ink bg-highlight px-3 text-sm font-bold"
          >{{
            director.name
          }}</span
        >
        <button
          v-if="!editing"
          type="button"
          class="account-link"
          :disabled="disabled"
          @click="director = null"
        >
          Changer
        </button>
      </div>
      <template v-else>
        <div class="flex gap-2" role="search">
          <div class="relative min-w-0 flex-1">
            <Search
              :size="18"
              class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted"
              aria-hidden="true"
            />
            <input
              :id="`${uid}-director-search`"
              v-model="directorQuery"
              type="search"
              autocomplete="off"
              minlength="2"
              maxlength="200"
              class="account-input w-full pl-10!"
              placeholder="Nom du réalisateur"
              :aria-labelledby="`${uid}-director-label`"
              :disabled="disabled"
              @keydown.enter.prevent="searchDirectors"
            >
          </div>
          <button
            type="button"
            class="account-secondary shrink-0"
            :disabled="disabled || directorSearching || directorQuery.trim().length < 2"
          >
            <LoaderCircle
              v-if="directorSearching"
              :size="17"
              class="motion-safe:animate-spin"
              aria-hidden="true"
            />
            Rechercher
          </button>
        </div>
        <p v-if="directorSearchError" role="alert" class="account-alert">
          {{ directorSearchError }}
        </p>
        <ul
          v-if="directorResults.length"
          aria-label="Réalisateurs trouvés"
          class="max-h-64 divide-y divide-ink/15 overflow-y-auto border-2 border-ink/30"
        >
          <li v-for="result in directorResults" :key="result.id">
            <button
              type="button"
              class="flex min-h-11 w-full items-center justify-between gap-3 px-3 py-2 text-left text-sm hover:bg-subtle disabled:cursor-not-allowed disabled:opacity-60"
              :disabled="disabled || !!followedDirectorIds?.includes(result.id)"
              @click="chooseDirector(result)"
            >
              <span class="font-semibold">{{ result.name }}</span>
              <span class="shrink-0 text-xs text-muted">{{
                followedDirectorIds?.includes(result.id)
                  ? 'Déjà suivi'
                  : result.movie_count
                    ? `${result.movie_count} film${result.movie_count > 1 ? 's' : ''} sur MesSeances`
                    : ''
              }}</span>
            </button>
          </li>
        </ul>
        <p
          v-else-if="directorSearched && !directorSearching && !directorSearchError"
          class="text-sm text-muted"
          role="status"
        >
          Aucun réalisateur trouvé pour « {{ directorSearched }} ».
        </p>
      </template>
      <p v-if="directorAlreadyFollowed" role="status" class="text-sm">
        Une alerte existe déjà pour ce réalisateur.
      </p>
    </div>

    <div v-if="kind === 'planning_reminder'">
      <label :for="`${uid}-lead`" class="account-label">Délai du rappel</label>
      <select
        :id="`${uid}-lead`"
        v-model.number="leadMinutes"
        class="account-input w-full sm:w-auto"
        :disabled="disabled"
      >
        <option
          v-for="lead in leads"
          :key="lead"
          :value="lead"
          :disabled="usedReminderLeads?.includes(lead)"
        >
          {{ planningLeadLabel(lead) }} avant la séance{{
            usedReminderLeads?.includes(lead) ? ' (déjà créé)' : ''
          }}
        </option>
      </select>
    </div>

    <fieldset v-if="!planningKind" class="space-y-2" :disabled="disabled">
      <legend class="account-label">Cinémas concernés</legend>
      <label class="account-choice">
        <input
          v-model="scope"
          type="radio"
          :name="`${uid}-scope`"
          value="followed"
        >
        <span
          >Mes cinémas suivis
          <span class="font-normal text-muted"
            >({{ followedCount }})</span
          ></span
        >
      </label>
      <label class="account-choice">
        <input
          v-model="scope"
          type="radio"
          :name="`${uid}-scope`"
          value="preferred"
        >
        <span
          >Mes cinémas sélectionnés
          <span class="font-normal text-muted"
            >({{ preferredCount }})</span
          ></span
        >
      </label>
      <label class="account-choice">
        <input
          v-model="scope"
          type="radio"
          :name="`${uid}-scope`"
          value="custom"
        >
        <span>Une sélection personnalisée</span>
      </label>
      <p v-if="scopeWarning" role="status">{{ scopeWarning }}</p>
    </fieldset>

    <div v-if="!planningKind && scope === 'custom'" class="space-y-3">
      <label :for="`${uid}-search`" class="account-label"
        >Rechercher un cinéma ({{ custom.length }}/{{
          maxCustomTheaters
        }})</label
      >
      <div class="relative">
        <Search
          :size="18"
          class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted"
          aria-hidden="true"
        />
        <input
          :id="`${uid}-search`"
          v-model="query"
          type="search"
          autocomplete="off"
          class="account-input w-full pl-10!"
          placeholder="Nom ou ville"
          :disabled="disabled"
        >
      </div>
      <ul
        v-if="selected.length"
        aria-label="Cinémas choisis"
        class="flex flex-wrap gap-2"
      >
        <li v-for="theater in selected" :key="theater.id">
          <button
            type="button"
            class="inline-flex min-h-9 items-center gap-1.5 border-2 border-ink bg-highlight px-2 text-xs font-semibold hover:bg-primary-soft"
            :aria-label="`Retirer ${theater.name}`"
            :disabled="disabled"
            @click="toggleTheater(theater.id, false)"
          >
            {{ theater.name }}
            <X :size="14" aria-hidden="true" />
          </button>
        </li>
      </ul>
      <ul
        v-if="results.length"
        aria-label="Résultats"
        class="max-h-64 divide-y divide-ink/15 overflow-y-auto border-2 border-ink/30"
      >
        <li v-for="theater in results" :key="theater.id">
          <label
            class="flex min-h-11 cursor-pointer items-center gap-3 px-3 py-2 text-sm hover:bg-subtle has-disabled:cursor-not-allowed has-disabled:opacity-60"
          >
            <input
              type="checkbox"
              class="size-4 shrink-0 accent-ink"
              :checked="custom.includes(theater.id)"
              :disabled="disabled || (customFull && !custom.includes(theater.id))"
              @change="toggleTheater(theater.id, ($event.target as HTMLInputElement).checked)"
            >
            <span class="min-w-0">
              <span class="font-semibold">{{ theater.name }}</span>
              <span class="text-muted"> · {{ theater.city }}</span>
            </span>
          </label>
        </li>
      </ul>
      <p v-else-if="query.trim()" class="text-sm text-muted">
        Aucun cinéma ne correspond à cette recherche.
      </p>
      <p v-if="customFull" class="text-xs text-muted">
        Nombre maximal de cinémas atteint pour cette alerte.
      </p>
    </div>

    <label
      v-if="kind === 'cinema_activity'"
      class="flex min-h-11 cursor-pointer items-start gap-3 text-sm font-semibold"
    >
      <input
        v-model="includeReturns"
        type="checkbox"
        class="mt-0.5 size-5 shrink-0 accent-ink"
        :disabled="disabled"
      >
      <span>
        Inclure les reprises
        <span class="block text-xs font-normal text-muted"
          >Films de retour à l’affiche après au moins 28 jours sans
          séance.</span
        >
      </span>
    </label>

    <label
      v-if="pushAvailable"
      class="flex min-h-11 cursor-pointer items-start gap-3 text-sm font-semibold"
    >
      <input
        v-model="push"
        type="checkbox"
        class="mt-0.5 size-5 shrink-0 accent-ink"
        :disabled="disabled"
      >
      <span>
        Recevoir aussi en notification push
        <span class="block text-xs font-normal text-muted">{{
          pushDeviceCount
            ? 'Sur les appareils où les notifications sont activées.'
            : 'Activez les notifications sur un appareil, plus bas sur cette page.'
        }}</span>
      </span>
    </label>

    <label
      v-if="emailAvailable"
      class="flex min-h-11 cursor-pointer items-start gap-3 text-sm font-semibold"
    >
      <input
        v-model="email"
        type="checkbox"
        class="mt-0.5 size-5 shrink-0 accent-ink"
        :disabled="disabled"
      >
      <span>
        Inclure dans le résumé par e-mail
        <span class="block text-xs font-normal text-muted">{{
          digestEnabled
            ? 'Selon la fréquence choisie plus bas sur cette page.'
            : 'Choisissez une fréquence de résumé plus bas sur cette page.'
        }}</span>
      </span>
    </label>

    <p v-if="formError" role="alert" class="account-alert">{{ formError }}</p>

    <div class="flex flex-wrap gap-3">
      <button
        type="submit"
        class="account-primary"
        :disabled="disabled || saving"
      >
        {{
          saving ? 'Enregistrement…' : editing ? 'Enregistrer' : 'Créer l’alerte'
        }}
      </button>
      <button
        type="button"
        class="account-secondary"
        :disabled="saving"
        @click="emit('cancel')"
      >
        Annuler
      </button>
    </div>
  </form>
</template>
