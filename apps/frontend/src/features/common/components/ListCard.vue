<script setup lang="ts">
import type { Size } from './kit'
import AppCard from './AppCard.vue'

/** A card of rows divided by lines; each child is a row, padded by `size`. */
withDefaults(defineProps<{ as?: 'ul' | 'ol' | 'div', size?: Size }>(), { as: 'ul', size: 'md' })

const ROW = { sm: '*:px-3 *:py-2', md: '*:px-4 *:py-3', lg: '*:px-5 *:py-4' }
</script>

<template>
  <AppCard :as="as" padding="none" class="m-0 list-none divide-y divide-default overflow-hidden p-0 *:list-none" :class="ROW[size]">
    <slot />
  </AppCard>
</template>
