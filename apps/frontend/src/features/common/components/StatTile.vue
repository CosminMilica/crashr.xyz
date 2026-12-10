<script setup lang="ts">
import type { Size, Tone } from './kit'
import AppCard from './AppCard.vue'

/** A number and what it counts, as a term of the `<dl>` around it. `row` puts the label beside the number. */
withDefaults(defineProps<{
  value: string | number
  label: string
  hint?: string
  layout?: 'stack' | 'row'
  size?: Size
  tone?: Tone
}>(), { layout: 'stack', size: 'md', tone: 'default', hint: undefined })

const VALUE = { sm: 'text-xl', md: 'text-2xl sm:text-[32px]', lg: 'text-[32px] sm:text-[40px]' }
</script>

<template>
  <AppCard
    :padding="size"
    :tone="tone"
    class="flex"
    :class="layout === 'row' ? 'flex-row-reverse items-center justify-end gap-3 py-3' : 'flex-col gap-1'"
  >
    <dt class="leading-tight font-bold" :class="[layout === 'row' ? 'text-sm' : 'text-xs sm:text-sm', tone === 'accent' ? 'text-crashr-200' : 'text-muted']">{{ label }}</dt>
    <dd class="m-0 flex flex-col gap-0.5">
      <span class="leading-none font-extrabold tabular-nums" :class="[layout === 'row' ? 'text-2xl' : VALUE[size], tone === 'accent' ? 'text-crashr-200' : '']">{{ value }}</span>
      <span v-if="hint" class="text-xs font-medium text-muted">{{ hint }}</span>
    </dd>
  </AppCard>
</template>
