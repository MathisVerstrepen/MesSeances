<script setup lang="ts">
import { getFrenchApiError } from '~/composables/useMesSeancesApi'
import {
  type ApiExample,
  type ApiExampleAnswer,
  apiExampleAnswer,
  apiSnippet,
  type ApiSnippetLanguage,
  apiSnippetLanguages,
  jsonTokens,
} from '~/utils/apiExamples'
import { apiTextParts } from '~/utils/apiText'

const props = defineProps<{
  examples: readonly ApiExample[]
  /** Site address shown in the requests. */
  site: string
  /** Answer of the first example, read with the page; null if it failed. */
  initial: ApiExampleAnswer | null
}>()

const api = useMesSeancesApi()
const exampleIndex = ref(0)
const optionIndex = ref(0)
const language = ref<ApiSnippetLanguage>('curl')
const example = computed(() => props.examples[exampleIndex.value]!)
const option = computed(() => example.value.options[optionIndex.value]!)

// The latest answer stays on screen, dimmed, until the next one arrives.
const answer = shallowRef(props.initial)
const pending = ref(false)
const error = ref(
  props.initial ? '' : 'L’exemple n’a pas pu être chargé. Réessayez.',
)
const answers = new Map<string, ApiExampleAnswer>()
if (props.initial) answers.set(option.value.path, props.initial)
let controller: AbortController | undefined

async function load() {
  controller?.abort()
  error.value = ''
  const { id } = example.value
  const { path } = option.value
  const known = answers.get(path)
  if (known) {
    answer.value = known
    pending.value = false
    return
  }
  const request = new AbortController()
  controller = request
  pending.value = true
  try {
    const next = apiExampleAnswer(
      id,
      await api.apiExample(id, path, request.signal),
    )
    answers.set(path, next)
    if (!request.signal.aborted) answer.value = next
  } catch (cause) {
    if (request.signal.aborted) return
    answer.value = null
    error.value = getFrenchApiError(cause)
  } finally {
    if (controller === request) pending.value = false
  }
}

function selectExample(index: number) {
  if (index === exampleIndex.value) return
  exampleIndex.value = index
  optionIndex.value = 0
  void load()
}

const tokenClasses = {
  key: 'font-semibold text-white',
  string: 'text-[#bcd3b7]',
  number: 'text-[#ffcf3f]',
  plain: 'text-[#d4d4d8]',
} as const
const tokens = computed(() => jsonTokens(answer.value?.json ?? ''))
onBeforeUnmount(() => controller?.abort())
</script>

<template>
  <div
    class="border-2 border-ink bg-surface shadow-[5px_5px_0_#27272a]"
    data-testid="api-examples"
  >
    <div
      class="grid grid-cols-2 gap-px border-b-2 border-ink bg-ink/25 lg:grid-cols-4"
      role="group"
      aria-label="Exemples de requêtes"
    >
      <button
        v-for="(item, index) in examples"
        :key="item.id"
        type="button"
        class="min-h-15 px-3.5 py-3 text-left text-sm leading-tight font-extrabold transition-colors focus-visible:relative focus-visible:z-10 lg:text-base"
        :class="
          index === exampleIndex
            ? 'bg-ink text-white'
            : 'bg-surface hover:bg-highlight'
        "
        :aria-pressed="index === exampleIndex"
        @click="selectExample(index)"
      >
        {{ item.label }}
      </button>
    </div>

    <div class="grid grid-cols-1 gap-3.5 border-b-2 border-ink p-4">
      <div class="flex flex-wrap items-end justify-between gap-3">
        <label class="grid min-w-0 gap-1.5 font-mono text-xs font-bold">
          {{ example.field }}
          <select
            v-model.number="optionIndex"
            class="editorial-field w-60! max-w-full font-sans text-[15px]! font-semibold"
            @change="load"
          >
            <option
              v-for="(item, index) in example.options"
              :key="item.path"
              :value="index"
            >
              {{ item.label }}
            </option>
          </select>
        </label>
        <div class="flex" role="group" aria-label="Langage de l’exemple">
          <button
            v-for="name in apiSnippetLanguages"
            :key="name"
            type="button"
            class="-ml-0.5 min-h-11 border-2 border-ink px-3 font-mono text-xs font-bold transition-colors first:ml-0 focus-visible:relative focus-visible:z-10"
            :class="
              name === language ? 'bg-highlight' : 'bg-surface hover:bg-subtle'
            "
            :aria-pressed="name === language"
            @click="language = name"
          >
            {{ name }}
          </button>
        </div>
      </div>
      <CodeBlock
        :code="apiSnippet(site, option.path, language)"
        label="requête"
      />
    </div>

    <div
      v-if="error"
      class="editorial-alert m-4 flex flex-wrap items-center justify-between gap-3 p-4"
      role="alert"
    >
      <p>{{ error }}</p>
      <button type="button" class="editorial-button-outline" @click="load">
        Réessayer
      </button>
    </div>
    <div
      v-else
      class="grid grid-cols-1 transition-opacity lg:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)]"
      :class="{ 'opacity-50': pending }"
      :aria-busy="pending"
    >
      <section
        class="flex min-w-0 flex-col"
        aria-labelledby="api-example-answer"
      >
        <div
          class="flex flex-wrap items-baseline justify-between gap-x-3 px-4 py-3"
        >
          <h2 id="api-example-answer" class="font-black">
            Réponse, raccourcie
          </h2>
          <a
            :href="option.path"
            target="_blank"
            rel="noopener nofollow"
            class="text-[13px] font-extrabold underline decoration-2 underline-offset-3 hover:text-primary"
            >Réponse complète<span class="sr-only"> (nouvel onglet)</span></a
          >
        </div>
        <pre
          class="max-h-[430px] grow overflow-auto bg-ink p-4 font-mono text-[13px] leading-relaxed lg:max-h-[540px]"
          tabindex="0"
          role="region"
          aria-label="Réponse de l’API, raccourcie"
        ><code><span
  v-for="(token, index) in tokens"
  :key="index"
  :class="tokenClasses[token.kind]"
>{{ token.text }}</span></code></pre>
      </section>
      <section
        class="min-w-0 border-t-2 border-ink lg:border-t-0 lg:border-l-2"
        aria-labelledby="api-example-shown"
      >
        <h2 id="api-example-shown" class="px-4 py-3 font-black">
          Une fois affichée
        </h2>
        <p v-if="answer?.rows.length === 0" class="px-4 pb-4 text-sm">
          Aucune séance pour cet exemple.
        </p>
        <ul class="divide-y divide-ink/20 px-4 pb-1">
          <li
            v-for="row in answer?.rows"
            :key="row.key"
            class="flex items-center justify-between gap-4 pt-3.5 pb-3.5 first:pt-0"
          >
            <div class="min-w-0">
              <h3 class="leading-tight font-black tracking-[-0.02em]">
                {{ row.title }}
              </h3>
              <p class="text-[13px] text-[#5f5f68]">{{ row.detail }}</p>
              <ul
                v-if="row.sessions.length > 0"
                class="mt-2 flex flex-wrap gap-1.5"
              >
                <li
                  v-for="(session, index) in row.sessions"
                  :key="index"
                  class="flex h-11 min-w-[78px] flex-col items-center justify-center border-2 border-ink px-1.5"
                >
                  <b class="leading-none font-black whitespace-nowrap">{{
                    session.time
                  }}</b>
                  <small
                    v-if="session.version"
                    class="mt-0.5 text-[11px] leading-tight font-bold whitespace-nowrap text-[#52525b]"
                    >{{
                      session.version
                    }}</small
                  >
                </li>
              </ul>
            </div>
            <p
              v-if="row.aside"
              class="shrink-0 text-right leading-tight font-black whitespace-nowrap tabular-nums"
            >
              {{ row.aside }}
              <span
                v-if="row.asideDetail"
                class="block text-xs font-semibold text-[#5f5f68]"
                >{{
                  row.asideDetail
                }}</span
              >
            </p>
          </li>
        </ul>
        <div
          v-if="answer && answer.rows.length > 0 && answer.notes.length > 0"
          class="space-y-1.5 border-t border-ink/20 px-4 py-3.5 text-[13px] leading-snug text-[#5f5f68]"
        >
          <p v-for="note in answer.notes" :key="note">
            <ApiText :parts="apiTextParts(note)" />
          </p>
        </div>
      </section>
    </div>
    <p class="sr-only" role="status">
      {{ pending ? 'Chargement de l’exemple' : '' }}
    </p>
  </div>
</template>
