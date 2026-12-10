<script setup lang="ts">
import type { Border, Size } from './kit'
import AppCard from './AppCard.vue'

/** What a page or a group says when it has nothing to show, and what to do about it (the `action` slot). */
withDefaults(defineProps<{ message: string, title?: string, icon?: string, size?: Size, border?: Border }>(), { size: 'lg', border: 'solid', title: undefined, icon: undefined })

const TEXT = { sm: 'text-sm', md: 'text-[15px]', lg: 'text-[15px]' }
</script>

<template>
  <AppCard :padding="size" :border="border" class="flex flex-col items-stretch gap-2.5">
    <div class="flex items-start gap-3">
      <UIcon v-if="icon" :name="icon" class="mt-0.5 size-5 shrink-0 text-dimmed" />
      <div class="flex min-w-0 flex-col gap-1">
        <h2 v-if="title" class="m-0 text-base font-extrabold">{{ title }}</h2>
        <p class="m-0 leading-normal font-medium text-muted" :class="TEXT[size]">{{ message }}</p>
      </div>
    </div>
    <slot name="action" />
  </AppCard>
</template>
