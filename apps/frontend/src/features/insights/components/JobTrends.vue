<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import { useElementSize } from '@vueuse/core'
import { languageTag, t } from '@/features/common/i18n'
import type { Insights } from '../api/insights.schema'
import { dayLabel } from '../format'
import { bucketSeries, niceTicks, tickIndices, type Grouping } from '../series'

const props = defineProps<{ trend: Insights['trend'], postings: Insights['postings'], days: number }>()
const emit = defineEmits<{ 'update:days': [days: number] }>()

const RANGES = [30, 90, 365]
const OPEN_HEIGHT = 150
const NEW_HEIGHT = 180
const AXIS = 22
const GUTTER = 40
const INSET = 8
const RADIUS = 4
// The drawing takes the box's real width, so lines, dots and labels keep their shape without styles.
const box = useTemplateRef<HTMLElement>('box')
const { width: measured } = useElementSize(box)
const width = computed(() => Math.round(measured.value) || 600)

const grouping = ref<Grouping>('day')
const points = computed(() => bucketSeries(props.trend, props.postings, grouping.value))
const opens = computed(() => points.value.flatMap((point, index) => (point.open === null ? [] : [{ index, value: point.open }])))
/** A line over fewer points reads as noise: a week of days, or three weeks. */
const hasOpenLine = computed(() => opens.value.length >= (grouping.value === 'week' ? 3 : 7))
const hasPostings = computed(() => props.postings.length > 0)

const plot = computed(() => width.value - GUTTER - 2 * INSET)
const slot = computed(() => plot.value / Math.max(1, points.value.length))
const x = (index: number) => GUTTER + INSET + slot.value * (index + 0.5)

const openTicks = computed(() => niceTicks(Math.max(...opens.value.map(point => point.value), 1)))
const yOpen = (value: number) => INSET + (1 - value / openTicks.value.at(-1)!) * (OPEN_HEIGHT - 2 * INSET)
const openLine = computed(() => opens.value.map((point, step) => `${step ? 'L' : 'M'}${x(point.index)},${yOpen(point.value)}`).join(' '))
const openArea = computed(() => {
  const first = opens.value[0]
  const last = opens.value.at(-1)
  return first && last ? `${openLine.value} L${x(last.index)},${OPEN_HEIGHT - INSET} L${x(first.index)},${OPEN_HEIGHT - INSET} Z` : ''
})

const newTicks = computed(() => niceTicks(Math.max(1, ...points.value.map(point => point.new ?? 0))))
const yNew = (value: number) => INSET + (1 - value / newTicks.value.at(-1)!) * (NEW_HEIGHT - 2 * INSET)
const barWidth = computed(() => Math.max(2, Math.min(24, slot.value * (grouping.value === 'week' ? 0.6 : 0.7))))
/** A column rounded at its top and square on the baseline. */
function column(left: number, top: number, w: number, bottom: number) {
  const r = Math.min(RADIUS, w / 2, bottom - top)
  return `M${left},${bottom} L${left},${top + r} Q${left},${top} ${left + r},${top} L${left + w - r},${top} Q${left + w},${top} ${left + w},${top + r} L${left + w},${bottom} Z`
}
const bars = computed(() => points.value.flatMap((point, index) => (point.new
  ? [{ index, key: point.day, d: column(x(index) - barWidth.value / 2, yNew(point.new), barWidth.value, NEW_HEIGHT - INSET) }]
  : [])))
const ticks = computed(() => tickIndices(points.value.length, width.value < 480 ? 3 : 5).map(index => ({
  index,
  label: dayLabel(points.value[index]!.day),
})))

const active = ref<number | null>(null)
const shown = computed(() => active.value ?? points.value.length - 1)
const point = computed(() => points.value[shown.value])
const number = (value: number) => value.toLocaleString(languageTag())
const when = (day: string) => (grouping.value === 'week' ? t.value.insights.weekOf(dayLabel(day)) : dayLabel(day))
const readout = computed(() => (point.value ? t.value.insights.dayValues(when(point.value.day), point.value.open, point.value.new) : ''))

function hover(event: PointerEvent) {
  const rect = (event.currentTarget as Element).getBoundingClientRect()
  if (!rect.width || !points.value.length) return
  const at = ((event.clientX - rect.left) * (width.value / rect.width) - GUTTER - INSET) / slot.value
  active.value = Math.min(points.value.length - 1, Math.max(0, Math.floor(at)))
}

function step(by: number) {
  active.value = Math.min(points.value.length - 1, Math.max(0, shown.value + by))
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div role="group" :aria-label="t.insights.groupBy" class="flex gap-1 rounded-[12px] bg-muted p-0.5" data-test="trend-grouping">
        <UButton
          v-for="option in (['day', 'week'] as const)"
          :key="option"
          :label="t.insights.grouping[option]"
          :aria-pressed="grouping === option"
          color="neutral"
          :variant="grouping === option ? 'solid' : 'ghost'"
          size="sm"
          @click="grouping = option; active = null"
        />
      </div>
      <div role="group" :aria-label="t.insights.range" class="flex gap-1 rounded-[12px] bg-muted p-0.5" data-test="trend-range">
        <UButton
          v-for="range in RANGES"
          :key="range"
          :label="t.insights.lastDays(range)"
          :aria-pressed="days === range"
          color="neutral"
          :variant="days === range ? 'solid' : 'ghost'"
          size="sm"
          @click="emit('update:days', range); active = null"
        />
      </div>
    </div>
    <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
      <p class="m-0 text-[15px] font-extrabold tabular-nums" aria-live="polite" data-test="trend-readout">{{ readout }}</p>
      <ul class="m-0 flex items-center gap-3 p-0 text-xs font-semibold text-muted" data-test="trend-legend">
        <li v-if="hasOpenLine" class="flex list-none items-center gap-1.5"><span class="h-0.5 w-3.5 rounded-full bg-crashr-300" />{{ t.insights.openJobs }}</li>
        <li v-if="hasPostings" class="flex list-none items-center gap-1.5"><span class="h-2.5 w-2 rounded-t-[3px] bg-crashr-500" />{{ grouping === 'week' ? t.insights.newPostingsWeek : t.insights.newPostings }}</li>
      </ul>
    </div>
    <div
      ref="box"
      class="flex touch-none flex-col gap-4 rounded-md outline-none focus-visible:ring-2 focus-visible:ring-primary"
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
        <template v-for="tick in openTicks" :key="tick">
          <line :x1="GUTTER" :x2="width" :y1="yOpen(tick)" :y2="yOpen(tick)" class="stroke-(--ui-border-muted)" stroke-width="1" />
          <text :x="GUTTER - 8" :y="yOpen(tick) + 4" text-anchor="end" class="fill-(--ui-text-dimmed) text-[11px] font-semibold">{{ number(tick) }}</text>
        </template>
        <path :d="openArea" class="fill-crashr-300" fill-opacity="0.1" />
        <path :d="openLine" fill="none" class="stroke-crashr-300" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />
        <line v-if="active !== null" :x1="x(shown)" :x2="x(shown)" :y1="0" :y2="OPEN_HEIGHT" class="stroke-(--ui-border-accented)" stroke-width="1" />
        <circle v-if="point?.open != null" :cx="x(shown)" :cy="yOpen(point.open)" r="5" class="fill-crashr-300 stroke-(--ui-bg-elevated)" stroke-width="2" />
      </svg>
      <svg v-if="hasPostings" class="block h-[180px] w-full" :viewBox="`0 0 ${width} ${NEW_HEIGHT}`" aria-hidden="true" data-test="new-panel">
        <template v-for="tick in newTicks" :key="tick">
          <line :x1="GUTTER" :x2="width" :y1="yNew(tick)" :y2="yNew(tick)" class="stroke-(--ui-border-muted)" stroke-width="1" />
          <text :x="GUTTER - 8" :y="yNew(tick) + 4" text-anchor="end" class="fill-(--ui-text-dimmed) text-[11px] font-semibold">{{ number(tick) }}</text>
        </template>
        <rect v-if="active !== null" :x="x(shown) - slot / 2" :y="0" :width="slot" :height="NEW_HEIGHT - INSET" rx="4" class="fill-(--ui-bg-accented)" fill-opacity="0.6" />
        <path
          v-for="bar in bars"
          :key="bar.key"
          :d="bar.d"
          :class="active === null || active === bar.index ? 'fill-crashr-500' : 'fill-crashr-500/45'"
          data-test="bar"
        />
      </svg>
      <svg v-if="hasOpenLine || hasPostings" class="-mt-3 block h-[22px] w-full" :viewBox="`0 0 ${width} ${AXIS}`" aria-hidden="true">
        <text
          v-for="(tick, at) in ticks"
          :key="tick.index"
          :x="x(tick.index)"
          :y="AXIS - 6"
          :text-anchor="ticks.length > 1 && at === 0 ? 'start' : at === ticks.length - 1 ? 'end' : 'middle'"
          class="fill-(--ui-text-dimmed) text-[11px] font-semibold"
          data-test="tick"
        >{{ tick.label }}</text>
      </svg>
    </div>
    <div class="sr-only">
      <table>
        <caption>{{ t.insights.jobTrends }}</caption>
        <thead><tr><th>{{ grouping === 'week' ? t.insights.week : t.insights.day }}</th><th>{{ t.insights.openJobs }}</th><th>{{ t.insights.newPostings }}</th></tr></thead>
        <tbody>
          <tr v-for="item in points" :key="item.day"><td>{{ when(item.day) }}</td><td>{{ item.open ?? '' }}</td><td>{{ item.new ?? '' }}</td></tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
