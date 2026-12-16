<script setup lang="ts">
import { computed, ref } from 'vue'
import SectionCard from '@/features/common/components/SectionCard.vue'
import SegmentedControl from '@/features/common/components/SegmentedControl.vue'
import { formatDate, t } from '@/features/common/i18n'
import type { Moment } from '@/features/applications/stages'
import { ACTIVITY_WEEKS, activityWeeks, longestRun, type ActivityPeriod } from '../activity'

/** What the person did each day, a dot per day and a column per week, interview days ringed. */
const props = defineProps<{ moments: Pick<Moment, 'kind' | 'at'>[], now: Date }>()

const STEP = 20
const LEFT = 32
const TOP = 18
const LEVELS = ['fill-(--ui-bg-accented)', 'fill-crashr-800', 'fill-crashr-600', 'fill-crashr-400']

const period = ref<ActivityPeriod>('6m')
const words = computed(() => t.value.profile.activity)
const periods = computed(() => (Object.keys(ACTIVITY_WEEKS) as ActivityPeriod[]).map(value => ({ value, label: words.value.periods[value], test: `activity-${value}` })))

const weeks = computed(() => activityWeeks(props.moments, ACTIVITY_WEEKS[period.value], props.now))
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
</script>

<template>
  <SectionCard :title="words.title" size="lg" data-test="activity">
    <template #actions>
      <SegmentedControl v-model="period" :options="periods" :label="words.period" size="sm" />
    </template>
    <p class="-mt-2 mb-0 text-[13px] font-medium text-muted" data-test="activity-summary">{{ summary }}</p>
    <svg :viewBox="`0 0 ${width} ${height}`" :width="width" :height="height" class="h-auto max-w-full" role="img" :aria-label="summary">
      <text v-for="month in months" :key="month.key" :x="month.x" y="11" class="fill-(--ui-text-dimmed) text-[11px] font-bold">{{ month.label }}</text>
      <text v-for="(label, row) in [words.weekdays.mon, '', words.weekdays.wed, '', words.weekdays.fri]" :key="row" x="0" :y="TOP + row * STEP + 14" class="fill-(--ui-text-dimmed) text-[11px] font-bold">{{ label }}</text>
      <g v-for="(week, column) in weeks" :key="column">
        <circle
          v-for="(day, row) in week"
          :key="row"
          :cx="LEFT + column * STEP + STEP / 2"
          :cy="TOP + row * STEP + STEP / 2"
          :r="day.interview ? 6 : 7"
          :class="[LEVELS[day.level], day.interview ? 'stroke-(--ui-warning)' : '']"
          :stroke-width="day.interview ? 2 : 0"
          :data-test="day.interview ? 'activity-interview' : day.count ? 'activity-day' : undefined"
        >
          <title>{{ words.day(formatDate(day.date, { day: 'numeric', month: 'short' }), day.count) }}</title>
        </circle>
      </g>
    </svg>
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
