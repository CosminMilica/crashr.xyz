<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import { useElementSize } from '@vueuse/core'
import { languageTag, t } from '@/features/common/i18n'
import type { Insights } from '../api/insights.schema'
import { dayLabel } from '../format'
import { daySeries, tickIndices } from '../series'

const props = defineProps<{ trend: Insights['trend'], postings: Insights['postings'] }>()

const OPEN_HEIGHT = 150
const NEW_HEIGHT = 64
const AXIS = 22
const GUTTER = 36
const INSET = 6
// The drawing takes the box's real width, so lines, dots and labels keep their shape without styles.
const box = useTemplateRef<HTMLElement>('box')
const { width: measured } = useElementSize(box)
const width = computed(() => Math.round(measured.value) || 600)

const points = computed(() => daySeries(props.trend, props.postings))
const opens = computed(() => points.value.flatMap((point, index) => (point.open === null ? [] : [{ index, value: point.open }])))
/** A line over fewer days reads as noise on a 90-day axis. */
const MIN_OPEN_DAYS = 7
const hasOpenLine = computed(() => opens.value.length >= MIN_OPEN_DAYS)
/** The postings panel takes the open line's height while that line has too few days to show. */
const newHeight = computed(() => (hasOpenLine.value ? NEW_HEIGHT : OPEN_HEIGHT))
const hasPostings = computed(() => props.postings.length > 0)

const x = (index: number) => GUTTER + INSET + (index / Math.max(1, points.value.length - 1)) * (width.value - GUTTER - 2 * INSET)
const range = computed(() => {
  const values = opens.value.map(point => point.value)
  const high = Math.max(...values)
  return { low: 0, high: high + Math.max(1, Math.round(high * 0.1)) }
})
const yOpen = (value: number) => INSET + (1 - (value - range.value.low) / (range.value.high - range.value.low)) * (OPEN_HEIGHT - 2 * INSET)
const openLine = computed(() => opens.value.map((point, step) => `${step ? 'L' : 'M'}${x(point.index)},${yOpen(point.value)}`).join(' '))
const openArea = computed(() => {
  const first = opens.value[0]
  const last = opens.value.at(-1)
  return first && last ? `${openLine.value} L${x(last.index)},${OPEN_HEIGHT - INSET} L${x(first.index)},${OPEN_HEIGHT - INSET} Z` : ''
})

const topNew = computed(() => Math.max(1, ...points.value.map(point => point.new ?? 0)))
const barWidth = computed(() => Math.max(1, Math.min(8, ((width.value - GUTTER - 2 * INSET) / Math.max(1, points.value.length)) * 0.6)))
const bars = computed(() => points.value.flatMap((point, index) => (point.new
  ? [{ day: point.day, x: x(index) - barWidth.value / 2, height: (point.new / topNew.value) * (newHeight.value - INSET), y: newHeight.value - (point.new / topNew.value) * (newHeight.value - INSET) }]
  : [])))
const ticks = computed(() => tickIndices(points.value.length, width.value < 480 ? 3 : 5).map((index, step, all) => ({
  index,
  label: dayLabel(points.value[index]!.day),
  anchor: all.length === 1 ? 'end' : step === 0 ? 'start' : step === all.length - 1 ? 'end' : 'middle',
})))

const active = ref<number | null>(null)
const shown = computed(() => active.value ?? points.value.length - 1)
const point = computed(() => points.value[shown.value])
const number = (value: number) => value.toLocaleString(languageTag())
const readout = computed(() => (point.value ? t.value.insights.dayValues(dayLabel(point.value.day), point.value.open, point.value.new) : ''))

function hover(event: PointerEvent) {
  const rect = (event.currentTarget as Element).getBoundingClientRect()
  if (!rect.width || !points.value.length) return
  const plot = ((event.clientX - rect.left) * (width.value / rect.width) - GUTTER - INSET) / (width.value - GUTTER - 2 * INSET)
  active.value = Math.min(points.value.length - 1, Math.max(0, Math.round(plot * (points.value.length - 1))))
}

function step(by: number) {
  active.value = Math.min(points.value.length - 1, Math.max(0, shown.value + by))
}
</script>

<template>
  <div class="flex flex-col gap-2">
    <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
      <p class="m-0 text-sm font-bold tabular-nums" aria-live="polite" data-test="trend-readout">{{ readout }}</p>
      <ul class="m-0 flex items-center gap-3 p-0 text-xs font-semibold text-muted" data-test="trend-legend">
        <li v-if="hasOpenLine" class="flex list-none items-center gap-1.5"><span class="h-0.5 w-3.5 rounded-full bg-crashr-500" />{{ t.insights.openJobs }}</li>
        <li v-if="hasPostings" class="flex list-none items-center gap-1.5"><span class="h-2.5 w-1.5 rounded-sm bg-crashr-300" />{{ t.insights.newPostings }}</li>
      </ul>
    </div>
    <p class="m-0 text-xs font-semibold text-dimmed">{{ t.insights.axisJobs }}</p>
    <div
      ref="box"
      class="flex touch-none flex-col gap-3 rounded-md outline-none focus-visible:ring-2 focus-visible:ring-primary"
      tabindex="0"
      role="img"
      :aria-label="t.insights.jobTrends"
      data-test="trend-chart"
      @pointermove="hover"
      @pointerleave="active = null"
      @keydown.left.prevent="step(-1)"
      @keydown.right.prevent="step(1)"
      @blur="active = null"
    >
      <svg v-if="hasOpenLine" class="block h-[150px] w-full" :viewBox="`0 0 ${width} ${OPEN_HEIGHT}`" aria-hidden="true" data-test="open-panel">
        <line :x1="GUTTER" :x2="width" :y1="INSET" :y2="INSET" class="stroke-(--ui-border-muted)" stroke-width="1" />
        <line :x1="GUTTER" :x2="width" :y1="OPEN_HEIGHT - INSET" :y2="OPEN_HEIGHT - INSET" class="stroke-(--ui-border-muted)" stroke-width="1" />
        <text :x="GUTTER - 6" :y="INSET + 4" text-anchor="end" class="fill-(--ui-text-dimmed) text-[11px] font-semibold">{{ number(range.high) }}</text>
        <text :x="GUTTER - 6" :y="OPEN_HEIGHT - INSET + 4" text-anchor="end" class="fill-(--ui-text-dimmed) text-[11px] font-semibold">{{ number(range.low) }}</text>
        <path :d="openArea" class="fill-crashr-500" fill-opacity="0.1" />
        <path :d="openLine" fill="none" class="stroke-crashr-500" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />
        <line v-if="active !== null" :x1="x(shown)" :x2="x(shown)" :y1="0" :y2="OPEN_HEIGHT" class="stroke-(--ui-border-accented)" stroke-width="1" />
        <circle v-if="point?.open != null" :cx="x(shown)" :cy="yOpen(point.open)" r="5" class="fill-crashr-500 stroke-(--ui-bg-elevated)" stroke-width="2" />
      </svg>
      <svg v-if="hasPostings" class="block w-full" :class="hasOpenLine ? 'h-16' : 'h-[150px]'" :viewBox="`0 0 ${width} ${newHeight}`" aria-hidden="true" data-test="new-panel">
        <line :x1="GUTTER" :x2="width" :y1="newHeight - 0.5" :y2="newHeight - 0.5" class="stroke-(--ui-border-muted)" stroke-width="1" />
        <text :x="GUTTER - 6" :y="INSET + 4" text-anchor="end" class="fill-(--ui-text-dimmed) text-[11px] font-semibold">{{ number(topNew) }}</text>
        <text :x="GUTTER - 6" :y="newHeight - 2" text-anchor="end" class="fill-(--ui-text-dimmed) text-[11px] font-semibold">0</text>
        <rect v-for="bar in bars" :key="bar.day" :x="bar.x" :y="bar.y" :width="barWidth" :height="bar.height" rx="1" class="fill-crashr-300" />
        <line v-if="active !== null" :x1="x(shown)" :x2="x(shown)" :y1="0" :y2="newHeight" class="stroke-(--ui-border-accented)" stroke-width="1" />
      </svg>
      <svg v-if="hasOpenLine || hasPostings" class="-mt-2 block h-[22px] w-full" :viewBox="`0 0 ${width} ${AXIS}`" aria-hidden="true">
        <text v-for="tick in ticks" :key="tick.index" :x="x(tick.index)" :y="AXIS - 6" :text-anchor="tick.anchor" class="fill-(--ui-text-dimmed) text-[11px] font-semibold" data-test="tick">{{ tick.label }}</text>
      </svg>
    </div>
    <p class="m-0 self-end text-xs font-semibold text-dimmed">{{ t.insights.axisDays }}</p>
    <div class="sr-only">
      <table>
        <caption>{{ t.insights.jobTrends }}</caption>
        <thead><tr><th>{{ t.insights.day }}</th><th>{{ t.insights.openJobs }}</th><th>{{ t.insights.newPostings }}</th></tr></thead>
        <tbody>
          <tr v-for="item in points" :key="item.day"><td>{{ dayLabel(item.day) }}</td><td>{{ item.open ?? '' }}</td><td>{{ item.new ?? '' }}</td></tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
