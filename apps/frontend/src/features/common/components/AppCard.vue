<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, type RouteLocationRaw } from 'vue-router'
import type { Border, Tone } from './kit'

/**
 * The bordered box every page builds on. A `to` makes the whole card a link (give it a display class). `selected`
 * makes it a card the person picks: a thick border, blue when picked.
 */
const props = withDefaults(defineProps<{
  as?: string
  to?: RouteLocationRaw
  padding?: 'none' | 'sm' | 'md' | 'lg'
  border?: Border
  tone?: Tone | 'muted' | 'accented'
  selected?: boolean
}>(), { as: 'div', padding: 'md', border: 'solid', tone: 'default', selected: undefined, to: undefined })

const TONE = {
  default: 'border-default bg-elevated',
  muted: 'border-default bg-muted',
  accented: 'border-transparent bg-accented',
  accent: 'border-crashr-800 bg-crashr-950',
  success: 'border-success/30 bg-success/10',
  warning: 'border-warning/30 bg-warning/10',
  danger: 'border-error/30 bg-error/10',
}
const PADDING = { none: '', sm: 'p-3', md: 'p-4', lg: 'p-[22px]' }
const BORDER = { solid: 'border', dashed: 'border-[1.5px] border-dashed', none: 'border-0' }

const classes = computed(() => [
  'rounded-[14px]',
  props.selected === undefined ? [TONE[props.tone], BORDER[props.border]] : ['border-2 transition-colors', props.selected ? 'border-crashr-500 bg-crashr-950' : 'border-default bg-elevated hover:border-accented'],
  PADDING[props.padding],
  props.to ? 'transition-colors hover:border-accented hover:bg-accented/40 focus-visible:outline-2 focus-visible:outline-primary' : '',
])
</script>

<template>
  <RouterLink v-if="to" :to="to" :class="classes"><slot /></RouterLink>
  <component :is="as" v-else :class="classes"><slot /></component>
</template>
