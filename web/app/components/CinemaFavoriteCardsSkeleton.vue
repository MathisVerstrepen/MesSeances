<template>
  <div class="mt-4 flex gap-4 overflow-hidden pt-1.5 pb-3">
    <div
      v-for="index in 3"
      :key="index"
      class="skeleton h-48 w-[85%] shrink-0 rounded-[0.4rem] border-2 border-ink/20 sm:h-52 sm:w-[calc((100%-1rem)/2)] lg:w-[calc((100%-2rem)/3)]"
    />
  </div>
</template>
