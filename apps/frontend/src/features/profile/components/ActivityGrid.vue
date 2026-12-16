<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import SectionCard from '@/features/common/components/SectionCard.vue'
import SegmentedControl from '@/features/common/components/SegmentedControl.vue'
import { formatDate, t } from '@/features/common/i18n'
import { ACTIVITY_WEEKS, activityWeeks, dayKey, longestRun, type ActivityPeriod, type Day, type HistoryRow } from '../activity'

/**
 * What the person did each day, a dot per day and a column per week, interview days ringed. A day with something
 * done shows it in a tooltip and opens that day of the history.
 */
const props = defineProps<{ rows: HistoryRow[], now: Date }>()
const emit = defineEmits<{ pick: [date: Date] }>()

const STEP = 20
const LEFT = 32
const TOP = 18
const LEVELS = ['fill-(--ui-bg-accented)', 'fill-crashr-800', 'fill-crashr-600', 'fill-crashr-400']
/** The lines a tooltip shows before "+N more". */
const SHOWN = 5

const period = ref<ActivityPeriod>('6m')
const words = computed(() => t.value.profile.activity)
const periods = computed(() => (Object.keys(ACTIVITY_WEEKS) as ActivityPeriod[]).map(value => ({ value, label: words.value.periods[value], test: `activity-${value}` })))

const weeks = computed(() => activityWeeks(props.rows, ACTIVITY_WEEKS[period.value], props.now))
const days = computed(() => weeks.value.flat())
const summary = computed(() => words.value.summary(
  days.value.reduce((sum, day) => sum + day.count, 0),
  ACTIVITY_WEEKS[period.value],
  longestRun(days.value),
))
const months = computed(() => weeks.value.flatMap((week, column) => {
  const month = week[0]!.date.getMonth()
  return column > 0 && month !== weeks.value[column - 1]![0]!.date.getMonth()
    ? [{ key: column, x: LEFT + column * STEP, label: formatDate(week[0]!.date, { month: 'short' }) }]
    : []
}))
const width = computed(() => LEFT + weeks.value.length * STEP)
const height = TOP + 7 * STEP

const byDay = computed(() => {
  const map = new Map<string, HistoryRow[]>()
  for (const row of props.rows) map.set(dayKey(row.at), [...(map.get(dayKey(row.at)) ?? []), row])
  return map
})
const label = (day: Day) => words.value.day(formatDate(day.date, { day: 'numeric', month: 'short' }), day.count)

const hovered = shallowRef<{ day: Day, element: Element } | null>(null)
const tip = computed(() => {
  if (!hovered.value) return null
  const rows = byDay.value.get(dayKey(hovered.value.day.date)) ?? []
  return { label: label(hovered.value.day), rows: rows.slice(0, SHOWN), more: Math.max(0, rows.length - SHOWN) }
})
function show(day: Day, event: Event) {
  if (day.count) hovered.value = { day, element: event.currentTarget as Element }
}
function pick(day: Day) {
  if (!day.count) return
  hovered.value = null
  emit('pick', day.date)
}
</script>

<template>
  <SectionCard :title="words.title" size="lg" data-test="activity">
    <template #actions>
      <SegmentedControl v-model="period" :options="periods" :label="words.period" size="sm" />
    </template>
    <p class="-mt-2 mb-0 text-[13px] font-medium text-muted" data-test="activity-summary">{{ summary }}</p>
    <svg :viewBox="`0 0 ${width} ${height}`" :width="width" :height="height" class="h-auto max-w-full" role="group" :aria-label="summary">
      <text v-for="month in months" :key="month.key" :x="month.x" y="11" class="fill-(--ui-text-dimmed) text-[11px] font-bold" aria-hidden="true">{{ month.label }}</text>
      <text v-for="(weekday, row) in [words.weekdays.mon, '', words.weekdays.wed, '', words.weekdays.fri]" :key="row" x="0" :y="TOP + row * STEP + 14" class="fill-(--ui-text-dimmed) text-[11px] font-bold" aria-hidden="true">{{ weekday }}</text>
      <g v-for="(week, column) in weeks" :key="column">
        <circle
          v-for="(day, row) in week"
          :key="row"
          :cx="LEFT + column * STEP + STEP / 2"
          :cy="TOP + row * STEP + STEP / 2"
          :r="day.interview ? 6 : 7"
          :class="[LEVELS[day.level], day.interview ? 'stroke-(--ui-warning)' : '', day.count ? 'cursor-pointer outline-none hover:opacity-80 focus-visible:stroke-(--ui-text-highlighted)' : '']"
          :stroke-width="day.interview || day.count ? 2 : 0"
          :role="day.count ? 'button' : undefined"
          :tabindex="day.count ? 0 : undefined"
          :aria-label="day.count ? label(day) : undefined"
          :data-test="day.interview ? 'activity-interview' : day.count ? 'activity-day' : undefined"
          @pointerenter="show(day, $event)"
          @pointerleave="hovered = null"
          @focus="show(day, $event)"
          @blur="hovered = null"
          @click="pick(day)"
          @keydown.enter.prevent="pick(day)"
          @keydown.space.prevent="pick(day)"
        />
      </g>
    </svg>
    <UTooltip
      :open="Boolean(tip)"
      :reference="hovered?.element"
      :content="{ side: 'top', sideOffset: 6 }"
      :delay-duration="0"
      :ui="{ content: 'h-auto max-w-80 items-start rounded-lg bg-elevated px-3 py-2' }"
    >
      <template #content>
        <div v-if="tip" class="flex max-w-72 flex-col gap-1.5 py-1" data-test="activity-tip">
          <b class="text-[13px] font-extrabold">{{ tip.label }}</b>
          <ul class="m-0 flex list-none flex-col gap-1 p-0">
            <li v-for="row in tip.rows" :key="row.key" class="flex min-w-0 items-center gap-1.5 text-xs">
              <UIcon :name="row.icon" class="size-3.5 flex-none" :class="row.kind === 'interviews' ? 'text-warning' : 'text-crashr-400'" />
              <span class="truncate"><b class="font-bold">{{ row.title }}</b> <span class="text-muted">· {{ row.job }}</span></span>
            </li>
          </ul>
          <span v-if="tip.more" class="text-xs font-semibold text-muted">{{ words.moreLines(tip.more) }}</span>
          <span class="text-[11px] font-semibold text-dimmed">{{ words.openDay }}</span>
        </div>
      </template>
    </UTooltip>
    <div class="flex flex-wrap items-center gap-x-5 gap-y-2 text-xs font-bold text-muted" aria-hidden="true">
      <span class="flex items-center gap-1.5">
        {{ words.less }}
        <span class="size-3 rounded-full bg-accented" />
        <span class="size-3 rounded-full bg-crashr-800" />
        <span class="size-3 rounded-full bg-crashr-600" />
        <span class="size-3 rounded-full bg-crashr-400" />
        {{ words.more }}
      </span>
      <span class="flex items-center gap-1.5"><span class="size-3 rounded-full border-2 border-warning" />{{ words.interviewDay }}</span>
      <span>{{ words.counted }}</span>
    </div>
  </SectionCard>
</template>
