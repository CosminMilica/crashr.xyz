<script setup lang="ts">
import type { Size } from './kit'
import AppAlert from './AppAlert.vue'

/** A placeholder while the data loads, the error when it cannot, and the slot once it is there. */
withDefaults(defineProps<{
  loading: boolean
  error?: boolean
  errorTitle: string
  errorDescription?: string
  retryLabel?: string
  size?: Size
}>(), { error: false, size: 'md', errorDescription: undefined, retryLabel: undefined })
defineEmits<{ retry: [] }>()

const HEIGHT = { sm: 'h-24', md: 'h-40', lg: 'h-64' }
</script>

<template>
  <slot v-if="loading" name="loading"><USkeleton class="w-full rounded-[14px]" :class="HEIGHT[size]" /></slot>
  <AppAlert
    v-else-if="error"
    :title="errorTitle"
    :description="errorDescription"
    :actions="retryLabel ? [{ label: retryLabel, color: 'neutral', onClick: () => $emit('retry') }] : undefined"
  />
  <slot v-else />
</template>
