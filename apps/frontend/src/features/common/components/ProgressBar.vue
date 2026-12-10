<script setup lang="ts">
withDefaults(defineProps<{ value: number, label: string, size?: 'xs' | 'sm' | 'md', tone?: 'accent' | 'muted' }>(), { size: 'sm', tone: 'accent' })

const SIZE = { xs: 'h-1', sm: 'h-1.5', md: 'h-2.5' }
</script>

<template>
  <div
    role="progressbar"
    :aria-label="label"
    :aria-valuenow="value"
    aria-valuemin="0"
    aria-valuemax="100"
    class="overflow-hidden rounded-full bg-ink-800"
    :class="SIZE[size]"
  >
    <div class="h-full rounded-full transition-[width]" :class="tone === 'accent' ? 'bg-crashr-500' : 'bg-ink-400'" :style="{ width: `${Math.min(100, Math.max(0, value))}%` }" />
  </div>
</template>
