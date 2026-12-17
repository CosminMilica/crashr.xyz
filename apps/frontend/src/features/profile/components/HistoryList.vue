<script setup lang="ts">
import { computed, ref } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import EmptyState from '@/features/common/components/EmptyState.vue'
import FilterChips from '@/features/common/components/FilterChips.vue'
import SectionCard from '@/features/common/components/SectionCard.vue'
import { formatDate, t } from '@/features/common/i18n'
import { dayKey, historyDays, type HistoryRow, type Tone } from '../activity'

/**
 * What happened to the person's applications as a timeline: a card per day, newest first, a line per job with that
 * day's steps; the dot takes the day's most telling step. `day` keeps one day of it.
 */
const props = defineProps<{ rows: HistoryRow[] }>()
const day = defineModel<Date | null>('day', { default: null })

/** The days shown before Show earlier days. */
const FIRST = 7

type Filter = 'all' | 'applications' | 'interviews'
const filter = ref<Filter>('all')
const all = ref(false)
const words = computed(() => t.value.profile.history)

const DOT: Record<Tone, string> = {
  saved: 'border-(--ui-text-dimmed)',
  cv: 'border-crashr-500',
  sent: 'border-crashr-400',
  answered: 'border-success',
  closed: 'border-error',
  interview: 'border-warning',
  offer: 'border-success',
}
const CHIP: Record<Tone, string> = {
  saved: 'bg-accented text-muted',
  cv: 'bg-crashr-900 text-crashr-400',
  sent: 'bg-crashr-800 text-crashr-200',
  answered: 'bg-success/15 text-success',
  closed: 'bg-error/15 text-error',
  interview: 'bg-warning/15 text-warning',
  offer: 'bg-success/15 text-success',
}

const onDay = computed(() => (day.value ? props.rows.filter(row => dayKey(row.at) === dayKey(day.value!)) : props.rows))
const options = computed(() => (['all', 'applications', 'interviews'] as const).map(value => ({
  value,
  label: words.value.filters[value],
  count: onDay.value.filter(row => value === 'all' || row.kind === value).length,
  test: `history-${value}`,
})))
const days = computed(() => historyDays(onDay.value.filter(row => filter.value === 'all' || row.kind === filter.value)))
const shown = computed(() => (all.value || day.value ? days.value : days.value.slice(0, FIRST)))
</script>

<template>
  <SectionCard :title="words.title" size="lg" data-test="profile-history">
    <template v-if="rows.length" #actions>
      <div class="flex flex-wrap items-center gap-2">
        <AppButton v-if="day" icon="i-lucide-x" :label="words.allDays" size="sm" data-test="history-all-days" @click="day = null" />
        <FilterChips v-model="filter" :options="options" :label="words.show" size="sm" />
      </div>
    </template>
    <EmptyState v-if="!rows.length" :message="words.empty" size="md" border="dashed">
      <template #action>
        <AppButton :to="{ name: 'crashr-jobs' }" :label="words.findJobs" class="self-start" />
      </template>
    </EmptyState>
    <template v-else>
      <ol class="m-0 flex list-none flex-col p-0">
        <li v-for="(item, index) in shown" :key="item.key" class="grid grid-cols-[2.75rem_1.5rem_minmax(0,1fr)] gap-x-2.5" data-test="history-day">
          <div class="flex flex-col items-end pt-2.5 leading-none">
            <b class="text-lg font-extrabold tabular-nums">{{ item.date.getDate() }}</b>
            <span class="mt-1 text-xs font-bold text-dimmed">{{ formatDate(item.date, { month: 'short' }) }}</span>
          </div>
          <div class="relative flex justify-center" aria-hidden="true">
            <span class="absolute w-0.5 bg-accented" :class="[index === 0 ? 'top-3.5' : 'top-0', index === shown.length - 1 ? 'h-3.5' : 'bottom-0']" />
            <span class="relative mt-3.5 size-3.5 rounded-full border-[3px] bg-elevated" :class="DOT[item.tone]" data-test="history-dot" />
          </div>
          <div class="min-w-0 pb-3.5">
            <section class="flex flex-col gap-2.5 rounded-xl border border-default bg-default px-3.5 py-3" :aria-label="formatDate(item.date, { weekday: 'long', day: 'numeric', month: 'long' })">
              <div class="flex justify-between gap-2 text-xs font-extrabold tracking-wider text-dimmed uppercase">
                <span>{{ formatDate(item.date, { weekday: 'long' }) }}</span>
                <span>{{ words.things(item.count) }}</span>
              </div>
              <div v-for="job in item.jobs" :key="job.jobId" class="flex flex-wrap items-center gap-x-3 gap-y-2" data-test="history-job">
                <span class="flex size-[30px] flex-none items-center justify-center rounded-lg bg-accented text-[13px] font-black text-toned" aria-hidden="true">{{ job.company.trim().charAt(0).toUpperCase() }}</span>
                <RouterLink :to="{ name: 'crashr-job', params: { id: job.jobId } }" class="flex min-w-0 flex-[1_1_12rem] flex-col gap-px hover:underline">
                  <b class="truncate text-sm font-extrabold">{{ job.company }}</b>
                  <span class="truncate text-[13px] font-semibold text-muted">{{ job.role }}</span>
                </RouterLink>
                <ol class="m-0 flex list-none flex-wrap items-center gap-1 p-0">
                  <li v-for="(step, n) in job.steps" :key="step.key" class="flex items-center gap-1">
                    <UIcon v-if="n" name="i-lucide-arrow-right" class="size-3 text-dimmed" aria-hidden="true" />
                    <span class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-extrabold" :class="CHIP[step.tone]" data-test="history-step">
                      <UIcon :name="step.icon" class="size-3.5" aria-hidden="true" />{{ step.title }}
                    </span>
                  </li>
                </ol>
              </div>
            </section>
          </div>
        </li>
      </ol>
      <AppButton v-if="!day && days.length > FIRST" kind="link" :label="all ? words.showLess : words.seeAll" class="ms-[4.25rem] self-start px-0" @click="all = !all" />
    </template>
  </SectionCard>
</template>
