<script setup lang="ts">
import type { ButtonProps } from '@nuxt/ui'

/** A notice across the content: a failure, a warning, a fact about what the page shows. */
withDefaults(defineProps<{
  title: string
  description?: string
  tone?: 'neutral' | 'info' | 'success' | 'warning' | 'danger'
  icon?: string
  actions?: ButtonProps[]
}>(), { tone: 'danger', description: undefined, icon: undefined, actions: undefined })

const COLOR = { neutral: 'neutral', info: 'primary', success: 'success', warning: 'warning', danger: 'error' } as const
</script>

<template>
  <UAlert :title="title" :description="description" :color="COLOR[tone]" variant="subtle" :icon="icon" :actions="actions" />
</template>
