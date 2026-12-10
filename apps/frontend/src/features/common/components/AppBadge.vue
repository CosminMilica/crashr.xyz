<script setup lang="ts">
import type { Size } from './kit'

/** A short status beside a title: closed, new, an offer. */
withDefaults(defineProps<{
  label?: string
  tone?: 'neutral' | 'accent' | 'success' | 'warning' | 'danger'
  variant?: 'soft' | 'outline' | 'subtle'
  size?: Size
  icon?: string
}>(), { tone: 'neutral', variant: 'soft', size: 'sm', label: undefined, icon: undefined })

const COLOR = { neutral: 'neutral', accent: 'primary', success: 'success', warning: 'warning', danger: 'error' } as const
</script>

<template>
  <UBadge :label="label" :color="COLOR[tone]" :variant="variant" :size="size" :icon="icon">
    <template v-for="(_, name) in $slots" #[name]="scope">
      <slot :name="name" v-bind="scope ?? {}" />
    </template>
  </UBadge>
</template>
