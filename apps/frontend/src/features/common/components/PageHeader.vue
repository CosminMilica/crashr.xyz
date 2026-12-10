<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import type { Size } from './kit'
import BackButton from './BackButton.vue'

/** The page's title, a line under it, a back link above it, and the page's actions on the right. */
withDefaults(defineProps<{
  title?: string
  subtitle?: string
  back?: RouteLocationRaw
  backLabel?: string
  size?: Size
  truncate?: boolean
}>(), { size: 'md', truncate: false, title: undefined, subtitle: undefined, back: undefined, backLabel: undefined })

const TITLE = {
  sm: 'text-[17px] font-extrabold',
  md: 'text-[28px] font-extrabold tracking-tight',
  lg: 'text-[34px] font-extrabold tracking-tight sm:text-[40px]',
}
const SUBTITLE = { sm: 'text-[13px] font-semibold', md: 'text-[15px] font-medium', lg: 'text-[17px] font-medium' }
</script>

<template>
  <header class="flex flex-col gap-1">
    <BackButton v-if="back" :fallback="back" :label="backLabel" class="mb-1" />
    <div class="flex items-end justify-between gap-3" :class="truncate ? '' : 'flex-wrap'">
      <div class="flex min-w-0 flex-col" :class="size === 'sm' ? 'gap-0.5' : 'gap-1'">
        <h1 class="m-0 leading-tight" :class="[TITLE[size], truncate ? 'truncate' : '']"><slot name="title">{{ title }}</slot></h1>
        <p v-if="subtitle || $slots.subtitle" class="m-0 leading-snug text-muted" :class="[SUBTITLE[size], truncate ? 'truncate' : '']">
          <slot name="subtitle">{{ subtitle }}</slot>
        </p>
        <slot />
      </div>
      <div v-if="$slots.actions" class="flex shrink-0 flex-wrap items-center gap-2">
        <slot name="actions" />
      </div>
    </div>
  </header>
</template>
