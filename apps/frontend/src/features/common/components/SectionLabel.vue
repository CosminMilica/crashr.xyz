<script setup lang="ts">
import type { Size, Tone } from './kit'

/** The small uppercase label over a group; a `count` sits beside it. */
withDefaults(defineProps<{ as?: string, count?: number | string, tone?: Tone | 'muted' | 'dimmed', size?: Size }>(), { as: 'h2', tone: 'muted', size: 'md', count: undefined })

const TONE = { muted: 'text-muted', dimmed: 'text-dimmed', default: 'text-toned', accent: 'text-crashr-300', success: 'text-success', warning: 'text-warning', danger: 'text-error' }
const SIZE = { sm: 'text-[11px]', md: 'text-xs', lg: 'text-sm' }
</script>

<template>
  <component :is="as" class="m-0 font-extrabold tracking-wider uppercase" :class="[TONE[tone], SIZE[size], count === undefined ? '' : 'flex items-center gap-2']">
    <slot />
    <span v-if="count !== undefined" class="font-bold text-dimmed">{{ count }}</span>
  </component>
</template>
