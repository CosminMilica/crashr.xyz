<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import { useElementSize } from '@vueuse/core'
import { languageTag, t } from '@/features/common/i18n'
import type { TrendPoint } from '../api/insights.schema'
import { dayLabel } from '../format'

const props = defineProps<{ points: TrendPoint[] }>()

const HEIGHT = 176
const INSET = 8
// The drawing takes the box's real width, so the line, the dot and the crosshair keep their shape without styles.
const box = useTemplateRef<HTMLElement>('box')
const { width: measured } = useElementSize(box)
const width = computed(() => Math.round(measured.value) || 600)

const active = ref<number | null>(null)
const values = computed(() => props.points.map(point => point.open))
/** The value range, padded so the line never touches the top or the bottom. */
const range = computed(() => {
  const low = Math.min(...values.value)
  const high = Math.max(...values.value)
  const pad = Math.max(1, Math.round((high - low) * 0.1))
  return { low: Math.max(0, low - pad), high: high + pad }
})
const x = (index: number) => INSET + (index / Math.max(1, props.points.length - 1)) * (width.value - 2 * INSET)
const y = (value: number) => INSET + (1 - (value - range.value.low) / (range.value.high - range.value.low)) * (HEIGHT - 2 * INSET)
const line = computed(() => values.value.map((value, index) => `${index ? 'L' : 'M'}${x(index)},${y(value)}`).join(' '))
const area = computed(() => `${line.value} L${x(props.points.length - 1)},${HEIGHT - INSET} L${x(0)},${HEIGHT - INSET} Z`)
const number = (value: number) => value.toLocaleString(languageTag())
const shown = computed(() => active.value ?? props.points.length - 1)
const point = computed(() => props.points[shown.value]!)

function hover(event: PointerEvent) {
  const rect = (event.currentTarget as Element).getBoundingClientRect()
  if (!rect.width) return
  active.value = Math.min(props.points.length - 1, Math.max(0, Math.round(((event.clientX - rect.left) / rect.width) * (props.points.length - 1))))
}

function step(by: number) {
  active.value = Math.min(props.points.length - 1, Math.max(0, shown.value + by))
}
</script>

<template>
  <div class="flex flex-col gap-1.5">
    <p class="m-0 text-sm font-bold tabular-nums" aria-live="polite" data-test="trend-readout">{{ t.insights.trendPoint(dayLabel(point.day), point.open) }}</p>
    <div class="flex gap-2">
      <div class="flex flex-col justify-between py-1 text-right text-xs font-semibold text-dimmed tabular-nums" aria-hidden="true">
        <span>{{ number(range.high) }}</span>
        <span>{{ number(range.low) }}</span>
      </div>
      <div
        ref="box"
        class="min-w-0 flex-1 touch-none rounded-md outline-none focus-visible:ring-2 focus-visible:ring-primary"
        tabindex="0"
        role="img"
        :aria-label="t.insights.trend"
        data-test="trend-chart"
        @pointermove="hover"
        @pointerleave="active = null"
        @keydown.left.prevent="step(-1)"
        @keydown.right.prevent="step(1)"
        @blur="active = null"
      >
        <svg class="block h-44 w-full" :viewBox="`0 0 ${width} ${HEIGHT}`" aria-hidden="true">
          <line :x1="0" :x2="width" :y1="INSET" :y2="INSET" class="stroke-(--ui-border-muted)" stroke-width="1" />
          <line :x1="0" :x2="width" :y1="HEIGHT - INSET" :y2="HEIGHT - INSET" class="stroke-(--ui-border-muted)" stroke-width="1" />
          <path :d="area" class="fill-crashr-500" fill-opacity="0.1" />
          <path :d="line" fill="none" class="stroke-crashr-500" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />
          <line v-if="active !== null" :x1="x(shown)" :x2="x(shown)" :y1="0" :y2="HEIGHT" class="stroke-(--ui-border-accented)" stroke-width="1" />
          <circle :cx="x(shown)" :cy="y(point.open)" r="5" class="fill-crashr-500 stroke-(--ui-bg-elevated)" stroke-width="2" />
        </svg>
      </div>
    </div>
    <div class="flex justify-between pl-10 text-xs font-semibold text-dimmed" aria-hidden="true">
      <span>{{ dayLabel(points[0]!.day) }}</span>
      <span>{{ dayLabel(points.at(-1)!.day) }}</span>
    </div>
    <table class="sr-only">
      <caption>{{ t.insights.trend }}</caption>
      <thead><tr><th>{{ t.insights.day }}</th><th>{{ t.insights.kpis.open }}</th></tr></thead>
      <tbody>
        <tr v-for="item in points" :key="item.day"><td>{{ dayLabel(item.day) }}</td><td>{{ item.open }}</td></tr>
      </tbody>
    </table>
  </div>
</template>
