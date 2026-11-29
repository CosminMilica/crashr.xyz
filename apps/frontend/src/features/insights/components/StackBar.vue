<script setup lang="ts">
import { computed } from 'vue'
import { languageTag } from '@/features/common/i18n'
import type { Segment } from '../breakdown'
import { percent } from '../format'

const props = defineProps<{ segments: Segment[], label: string }>()

const GAP = 0.8
const total = computed(() => props.segments.reduce((sum, segment) => sum + segment.open, 0))
// Drawn in SVG geometry: the app's content-security policy refuses inline styles.
const parts = computed(() => {
  const shown = props.segments.filter(segment => segment.open > 0)
  const room = 100 - GAP * Math.max(0, shown.length - 1)
  let x = 0
  return shown.map((segment) => {
    const width = (segment.open / Math.max(1, total.value)) * room
    const part = { ...segment, x, width }
    x += width + GAP
    return part
  })
})
</script>

<template>
  <div class="flex flex-col gap-2">
    <svg class="block h-3 w-full overflow-hidden rounded-full" viewBox="0 0 100 4" preserveAspectRatio="none" role="img" :aria-label="label">
      <rect v-for="part in parts" :key="part.key" :x="part.x" :width="part.width" height="4" :class="part.fill" />
    </svg>
    <ul class="m-0 flex flex-wrap gap-x-4 gap-y-1 p-0">
      <li v-for="segment in segments" :key="segment.key" class="flex list-none items-center gap-1.5 text-xs font-semibold">
        <span class="size-2.5 shrink-0 rounded-full" :class="segment.swatch" />
        <span>{{ segment.label }}</span>
        <span class="text-toned tabular-nums">{{ segment.open.toLocaleString(languageTag()) }}</span>
        <span class="text-muted tabular-nums">{{ percent(segment.open / Math.max(1, total)) }}%</span>
      </li>
    </ul>
  </div>
</template>
