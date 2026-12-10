<script setup lang="ts">
import type { Border, Size, Tone } from './kit'
import AppCard from './AppCard.vue'

/** A card with a heading, its actions on the right, and the content below. */
withDefaults(defineProps<{
  title?: string
  icon?: string
  as?: string
  headingAs?: string
  size?: Size
  border?: Border
  tone?: Tone | 'muted' | 'accented'
}>(), { as: 'section', headingAs: 'h2', size: 'md', border: 'solid', tone: 'default', title: undefined, icon: undefined })

const GAP = { sm: 'gap-2', md: 'gap-3', lg: 'gap-4' }
const HEADING = { sm: 'text-base', md: 'text-lg', lg: 'text-xl' }
</script>

<template>
  <AppCard :as="as" :padding="size === 'lg' ? 'lg' : size" :border="border" :tone="tone" class="flex flex-col" :class="GAP[size]">
    <div v-if="title || $slots.title || $slots.actions" class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
      <component :is="headingAs" class="m-0 flex min-w-0 items-center gap-2 leading-tight font-extrabold" :class="HEADING[size]">
        <UIcon v-if="icon" :name="icon" class="shrink-0 text-crashr-400" />
        <slot name="title">{{ title }}</slot>
      </component>
      <slot name="actions" />
    </div>
    <slot />
  </AppCard>
</template>
