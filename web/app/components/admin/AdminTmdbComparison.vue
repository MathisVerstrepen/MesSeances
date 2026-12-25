<script setup lang="ts">
import { Check, ExternalLink } from '@lucide/vue'
import type { AdminPendingMatch } from '~/types/api'
import {
  reviewRuntime,
  percent,
  providerLabel,
  type ComparisonColumn,
} from '~/utils/adminTmdbReview'

const props = defineProps<{
  match: AdminPendingMatch
  columns: ComparisonColumn[]
  selectedId: number | null
  /** Room for one column per film; otherwise films are stacked. */
  wide: boolean
  /** The film is being sent, or a TMDB job is running. */
  disabled: boolean
  /** A film replaces the current match, once confirmed in the action bar. */
  replacing?: boolean
}>()
const emit = defineEmits<{
  select: [id: number]
  confirm: [id: number]
  reload: [id: number]
}>()

const scroller = useTemplateRef<HTMLElement>('scroller')
const radioName = useId()

const label =
  'w-[78px] border-b border-zinc-300 bg-canvas py-1.5 pr-1 pl-3 text-left align-top font-mono text-[11px] font-bold text-muted min-[100rem]:w-[92px] min-[100rem]:py-[7px] min-[100rem]:pl-5'
const cell =
  'border-b border-zinc-300 px-[9px] py-1.5 align-top text-[13px] min-[100rem]:px-[11px] min-[100rem]:py-[7px]'
const source =
  'sticky left-0 z-[1] border-b border-r-2 border-b-zinc-300 border-r-ink bg-[#f8f7f2] px-[9px] py-1.5 align-top text-[13px] min-[100rem]:px-[11px] min-[100rem]:py-[7px]'

function columnClass(column: ComparisonColumn, index: number) {
  return [
    cell,
    index ? 'border-l border-l-zinc-300' : '',
    column.id === props.selectedId ? 'bg-highlight/30' : 'bg-surface',
  ]
}

function original(column: ComparisonColumn): string {
  if (!column.originalTitle) return '—'
  return column.originalTitle === column.title
    ? 'Identique'
    : column.originalTitle
}

/** Nothing can be said to be unknown before TMDB has answered. */
function unknown(column: ComparisonColumn, text: string): string {
  return column.details === 'loading' ? '…' : text
}

function origin(column: ComparisonColumn): string {
  if (column.origin === 'current') return 'Actuel'
  if (column.origin === 'search') return 'Recherche'
  return column.score === null ? 'Sans score' : percent(column.score)
}

const frenchDate = (date: string) => date.split('-').reverse().join('/')

/** The selected column may be out of sight once films were added. */
watch(
  () => [props.selectedId, props.columns.length],
  async () => {
    await nextTick()
    scroller.value
      ?.querySelector('[data-selected-column="true"]')
      ?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  },
)
</script>

<template>
  <div
    v-if="wide"
    ref="scroller"
    class="min-h-0 flex-1 overflow-auto overscroll-contain"
  >
    <table
      class="w-full table-fixed leading-[1.4] border-separate border-spacing-0 border-y-2 border-ink"
      :style="{
        minWidth: `${78 + (columns.length + 1) * 128}px`,
        maxWidth: `${92 + (columns.length + 1) * 260}px`,
      }"
    >
      <caption class="sr-only">
        {{ match.source_title }} comparé aux films TMDB
      </caption>
      <thead class="font-mono text-xs font-bold">
        <tr>
          <td :class="label" />
          <th scope="col" class="text-left font-bold" :class="source">
            Cinéma
          </th>
          <th
            v-for="(column, index) in columns"
            :key="column.id"
            scope="col"
            class="border-b border-b-zinc-300 p-0 text-left align-top"
            :class="[
              index ? 'border-l border-l-zinc-300' : '',
              column.id === selectedId ? 'bg-highlight' : 'bg-surface',
            ]"
            :data-selected-column="column.id === selectedId"
          >
            <button
              type="button"
              data-review-choice
              :aria-pressed="column.id === selectedId"
              class="flex w-full cursor-pointer items-center justify-between gap-1 px-[9px] py-1.5 hover:bg-highlight/40 min-[100rem]:py-2 focus-visible:ring-inset focus-visible:ring-offset-0 min-[100rem]:px-[11px]"
              @click="emit('select', column.id)"
            >
              <span class="sr-only">Choisir {{ column.title }}</span>
              <span
                class="min-w-5 border-[1.5px] border-current text-center text-[11px] leading-4 opacity-85"
                >{{
                  index + 1
                }}</span
              >
              <span class="truncate">{{ origin(column) }}</span>
            </button>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr>
          <th scope="row" :class="label">Affiche</th>
          <td :class="source">
            <AdminTmdbPoster
              :src="match.source_poster_url"
              :alt="`Affiche du cinéma : ${match.source_title}`"
              sizes="168px"
              :icon-size="30"
              class="w-full max-w-[104px] border-2 min-[100rem]:max-w-[168px]"
            />
          </td>
          <td
            v-for="(column, index) in columns"
            :key="column.id"
            :class="columnClass(column, index)"
            @click="emit('select', column.id)"
          >
            <AdminTmdbPoster
              :src="column.poster"
              :alt="`Affiche TMDB : ${column.title}`"
              sizes="168px"
              :icon-size="30"
              class="w-full max-w-[104px] border-2 min-[100rem]:max-w-[168px]"
            />
          </td>
        </tr>
        <tr>
          <th scope="row" :class="label">Titre</th>
          <td
            class="text-sm leading-tight font-bold [overflow-wrap:anywhere]"
            :class="source"
          >
            {{ match.source_title }}
          </td>
          <td
            v-for="(column, index) in columns"
            :key="column.id"
            class="text-sm leading-tight font-bold [overflow-wrap:anywhere]"
            :class="columnClass(column, index)"
            @click="emit('select', column.id)"
          >
            {{ column.title }}
          </td>
        </tr>
        <tr>
          <th scope="row" :class="label">Original</th>
          <td class="text-muted" :class="source">—</td>
          <td
            v-for="(column, index) in columns"
            :key="column.id"
            class="[overflow-wrap:anywhere]"
            :class="[
              columnClass(column, index),
              original(column) === column.originalTitle ? '' : 'text-muted',
            ]"
            @click="emit('select', column.id)"
          >
            {{ original(column) }}
          </td>
        </tr>
        <tr>
          <th scope="row" :class="label">Durée</th>
          <td class="font-bold" :class="source">
            {{
              match.source_runtime_minutes
                ? reviewRuntime(match.source_runtime_minutes)
                : 'Inconnue'
            }}
          </td>
          <td
            v-for="(column, index) in columns"
            :key="column.id"
            :class="columnClass(column, index)"
            @click="emit('select', column.id)"
          >
            <template v-if="column.runtime">
              {{ reviewRuntime(column.runtime) }}
              <AdminTmdbGap
                :source="match.source_runtime_minutes"
                :runtime="column.runtime"
              />
            </template>
            <span
              v-else-if="column.details === 'loading'"
              class="skeleton block h-4 w-16"
            />
            <span v-else class="text-muted">Inconnue</span>
          </td>
        </tr>
        <tr>
          <th scope="row" :class="label">Sortie</th>
          <td :class="source">
            <template v-if="match.source_release_date">{{
              frenchDate(match.source_release_date)
            }}</template>
            <span v-else class="text-muted">—</span>
          </td>
          <td
            v-for="(column, index) in columns"
            :key="column.id"
            :class="columnClass(column, index)"
            @click="emit('select', column.id)"
          >
            <span
              v-if="column.details === 'loading' && !column.year"
              class="skeleton block h-4 w-16"
            />
            <template v-else-if="column.year || column.language">
              <strong v-if="column.year">{{ column.year }}</strong
              ><span v-if="column.language" class="text-muted"
                >{{ column.year ? ' · ' : '' }}{{ column.language }}</span
              >
            </template>
            <span v-else class="text-muted">—</span>
          </td>
        </tr>
        <tr>
          <th scope="row" :class="label">Genres</th>
          <td :class="source">
            <template v-if="match.source_genres?.length">{{
              match.source_genres.join(', ')
            }}</template>
            <span v-else class="text-muted">—</span>
          </td>
          <td
            v-for="(column, index) in columns"
            :key="column.id"
            :class="columnClass(column, index)"
            @click="emit('select', column.id)"
          >
            <span
              v-if="column.details === 'loading'"
              class="skeleton block h-4 w-24"
            />
            <template v-else-if="column.genres.length">{{
              column.genres.join(', ')
            }}</template>
            <span v-else class="text-muted">—</span>
          </td>
        </tr>
        <tr>
          <th scope="row" :class="label">
            <span aria-hidden="true">Réalis.</span>
            <span class="sr-only">Réalisation</span>
          </th>
          <td class="text-muted" :class="source">—</td>
          <td
            v-for="(column, index) in columns"
            :key="column.id"
            :class="columnClass(column, index)"
            @click="emit('select', column.id)"
          >
            <span
              v-if="column.details === 'loading'"
              class="skeleton block h-4 w-24"
            />
            <template v-else-if="column.directors.length">{{
              column.directors.join(', ')
            }}</template>
            <span v-else class="text-muted">—</span>
          </td>
        </tr>
        <tr>
          <th scope="row" :class="label">Synopsis</th>
          <td :class="source">
            <p
              v-if="match.source_overview"
              :title="match.source_overview"
              class="line-clamp-5 text-[12.5px] leading-[1.42] min-[100rem]:line-clamp-[8]"
            >
              {{ match.source_overview }}
            </p>
            <span v-else class="text-muted">Non fourni</span>
          </td>
          <td
            v-for="(column, index) in columns"
            :key="column.id"
            :class="columnClass(column, index)"
            @click="emit('select', column.id)"
          >
            <span
              v-if="column.details === 'loading'"
              class="skeleton block h-20 w-full"
            />
            <button
              v-else-if="column.details === 'error'"
              type="button"
              class="cursor-pointer text-left text-primary underline underline-offset-2"
              @click.stop="emit('reload', column.id)"
            >
              Fiche TMDB illisible, réessayer
            </button>
            <p
              v-else-if="column.overview"
              :title="column.overview"
              class="line-clamp-5 text-[12.5px] leading-[1.42] min-[100rem]:line-clamp-[8]"
            >
              {{ column.overview }}
            </p>
            <span v-else class="text-muted">Non renseigné</span>
          </td>
        </tr>
        <tr>
          <th scope="row" :class="label">Fiche</th>
          <td :class="source">
            <a
              v-if="match.source_detail_url"
              :href="match.source_detail_url"
              target="_blank"
              rel="noopener noreferrer"
              class="inline-flex items-center gap-1 font-semibold text-accent hover:underline"
            >
              {{ providerLabel(match.source_provider) }}
              <ExternalLink :size="12" aria-hidden="true" />
              <span class="sr-only">(nouvel onglet)</span>
            </a>
            <span v-else class="text-muted">—</span>
          </td>
          <td
            v-for="(column, index) in columns"
            :key="column.id"
            :class="columnClass(column, index)"
          >
            <a
              :href="column.detailUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="inline-flex items-center gap-1 font-semibold text-accent hover:underline"
            >
              <span class="sr-only">TMDB</span>
              {{ column.id }}
              <ExternalLink :size="12" aria-hidden="true" />
              <span class="sr-only">(nouvel onglet)</span>
            </a>
          </td>
        </tr>
        <tr v-if="columns.length">
          <td class="border-b-0" :class="label" />
          <td class="border-b-0" :class="source" />
          <td
            v-for="(column, index) in columns"
            :key="column.id"
            class="border-b-0"
            :class="columnClass(column, index)"
          >
            <span
              v-if="column.origin === 'current'"
              class="inline-block border-2 border-ink bg-highlight px-1.5 font-mono text-[11.5px] font-bold"
              >Actuel</span
            >
            <span
              v-else-if="replacing && column.id === selectedId"
              class="inline-block border-2 border-ink bg-surface px-1.5 font-mono text-[11.5px] font-bold"
              >Remplaçant</span
            >
            <button
              v-else
              type="button"
              class="w-full px-1"
              :class="
                column.id === selectedId
                  ? 'editorial-button'
                  : 'editorial-button-outline'
              "
              :disabled="disabled"
              @click="emit('confirm', column.id)"
            >
              <Check :size="14" aria-hidden="true" />
              {{ replacing ? 'Choisir' : 'Associer' }}
              <span class="sr-only">{{ column.title }}</span>
              <AdminTmdbKey v-if="column.id === selectedId" label="↵" />
            </button>
          </td>
        </tr>
      </tbody>
    </table>
    <slot />
  </div>

  <div v-else class="flex-1">
    <fieldset class="min-w-0">
      <legend class="sr-only">Films TMDB</legend>
      <label
        v-for="column in columns"
        :key="column.id"
        class="grid cursor-pointer grid-cols-[20px_62px_minmax(0,1fr)] gap-3 border-b border-zinc-300 p-3"
        :class="
          column.id === selectedId
            ? 'bg-highlight/30 shadow-[inset_5px_0_0_#27272a]'
            : 'bg-surface'
        "
      >
        <AdminTmdbCheck
          type="radio"
          :name="radioName"
          :value="column.id"
          :checked="column.id === selectedId"
          @change="emit('select', column.id)"
        />
        <AdminTmdbPoster
          :src="column.poster"
          sizes="62px"
          class="w-full self-start border-2"
        />
        <span class="min-w-0 text-[13px] leading-snug">
          <span class="flex items-start justify-between gap-2">
            <strong class="text-sm [overflow-wrap:anywhere]">{{
              column.title
            }}</strong>
            <span
              v-if="column.origin !== 'search'"
              class="shrink-0 font-mono text-[11px] font-bold text-muted"
              >{{
                origin(column)
              }}</span
            >
          </span>
          <span class="block">
            <template
              v-if="column.originalTitle && column.originalTitle !== column.title"
              >{{ column.originalTitle }}
              ·
            </template><strong>{{
              column.year || unknown(column, 'Date inconnue')
            }}</strong>
          </span>
          <span class="my-0.5 flex flex-wrap items-center gap-1.5">
            {{
              column.runtime
                ? reviewRuntime(column.runtime)
                : unknown(column, 'Durée inconnue')
            }}
            <AdminTmdbGap
              :source="match.source_runtime_minutes"
              :runtime="column.runtime"
            />
          </span>
          <template v-if="column.id === selectedId">
            <span v-if="column.directors.length" class="block text-muted">{{
              column.directors.join(', ')
            }}</span>
            <span v-if="column.overview" class="line-clamp-4">{{
              column.overview
            }}</span>
            <button
              v-if="column.details === 'error'"
              type="button"
              class="block min-h-11 text-primary underline"
              @click.prevent="emit('reload', column.id)"
            >
              Fiche TMDB illisible, réessayer
            </button>
            <a
              :href="column.detailUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="inline-flex min-h-8 items-center gap-1 font-semibold text-accent"
            >
              <span class="sr-only">TMDB</span>
              {{ column.id }}
              <ExternalLink :size="12" aria-hidden="true" />
              <span class="sr-only">(nouvel onglet)</span>
            </a>
          </template>
        </span>
      </label>
    </fieldset>
    <slot />
  </div>
</template>
