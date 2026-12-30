<script setup lang="ts">
import type { ApiReference } from '~/utils/apiReference'

defineProps<{ groups: ApiReference['groups'] }>()
</script>

<template>
  <div v-for="group in groups" :key="group.name" class="mt-8">
    <h3 class="text-lg font-black">{{ group.name }}</h3>
    <div class="mt-3 divide-y divide-ink/25 border-2 border-ink bg-surface">
      <details
        v-for="route in group.routes"
        :id="route.id"
        :key="route.path"
        class="group scroll-mt-28"
      >
        <summary
          class="relative grid min-h-11 cursor-pointer list-none gap-x-5 gap-y-0.5 py-3 pr-11 pl-3.5 transition-colors group-open:border-b-2 group-open:border-ink group-open:bg-highlight hover:bg-highlight focus-visible:ring-inset sm:grid-cols-2 sm:items-center [&::-webkit-details-marker]:hidden"
        >
          <span class="font-mono text-sm font-bold [overflow-wrap:anywhere]">{{
            route.path
          }}</span>
          <span class="text-sm">{{ route.summary }}</span>
          <span
            aria-hidden="true"
            class="absolute top-1/2 right-3.5 -translate-y-1/2 font-mono text-xl leading-none font-black"
            ><span class="group-open:hidden">+</span
            ><span class="hidden group-open:inline">−</span></span
          >
        </summary>
        <div class="px-3.5 pt-4 pb-5 text-[15px]">
          <ApiTextBlocks
            v-if="route.description.length > 0"
            :blocks="route.description"
            class="mb-5"
          />
          <template v-if="route.parameters.length > 0">
            <h4 class="text-sm font-black">Paramètres</h4>
            <dl class="mt-1.5 divide-y divide-ink/15 text-sm">
              <div
                v-for="parameter in route.parameters"
                :key="parameter.name"
                class="grid gap-x-5 gap-y-0.5 py-2.5 sm:grid-cols-[12.5rem_minmax(0,1fr)]"
              >
                <dt>
                  <code
                    class="mr-2 font-mono font-bold [overflow-wrap:anywhere]"
                    >{{
                      parameter.name
                    }}</code
                  >
                  <span class="text-xs text-[#5f5f68] sm:block">{{
                    parameter.required ? `${parameter.type}, obligatoire` : parameter.type
                  }}</span>
                </dt>
                <dd class="max-w-[46em]">
                  <p><ApiText :parts="parameter.description" /></p>
                  <p v-if="parameter.values.length > 0">
                    Valeurs :
                    <template
                      v-for="(value, index) in parameter.values"
                      :key="value"
                      ><template v-if="index > 0">, </template>
                      <ApiText
                        :parts="[{ text: value, code: true }]"
                      /></template
                    >.
                  </p>
                  <p v-if="parameter.defaultValue">
                    Par défaut :
                    <ApiText
                      :parts="[{ text: parameter.defaultValue, code: true }]"
                    />.
                  </p>
                </dd>
              </div>
            </dl>
          </template>
          <h4 class="mt-5 text-sm font-black first:mt-0">
            {{
              route.list
                ? 'Réponse : une liste, avec pour chaque élément'
                : 'Réponse'
            }}
          </h4>
          <dl class="mt-1.5 divide-y divide-ink/15 text-sm">
            <div
              v-for="field in route.fields"
              :key="field.name"
              class="grid gap-x-5 gap-y-0.5 py-2.5 sm:grid-cols-[12.5rem_minmax(0,1fr)]"
            >
              <dt>
                <code
                  class="mr-2 font-mono font-bold [overflow-wrap:anywhere]"
                  >{{
                    field.name
                  }}</code
                >
                <span class="text-xs text-[#5f5f68] sm:block">{{
                  field.type
                }}</span>
              </dt>
              <dd class="max-w-[46em]">
                <ApiText :parts="field.description" />
              </dd>
            </div>
          </dl>
        </div>
      </details>
    </div>
  </div>
</template>
