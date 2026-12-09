<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ count: number, of: number }>()

// Drawn in SVG geometry: the app's content-security policy refuses inline styles.
const width = computed(() => (props.of > 0 ? Math.min(100, (100 * props.count) / props.of) : 0))
</script>

<template>
  <svg class="block h-2 w-full overflow-hidden rounded-full" viewBox="0 0 100 4" preserveAspectRatio="none" aria-hidden="true">
    <rect width="100" height="4" class="fill-(--ui-bg-accented)" />
    <rect v-if="width" :width="width" height="4" class="fill-crashr-500" />
  </svg>
</template>
