<script setup lang="ts">
import { computed, ref } from 'vue'
import { t } from '@/features/common/i18n'
import { OUTCOMES } from '../api/applications.schema'
import CountBar from '../components/CountBar.vue'
import { useApplicationsQuery, useSkipsQuery } from '../composables/useApplications'
import { useTrackedJobs } from '../composables/useTrackedJobs'
import { PERIODS, applicationStats, enough, type Dimension, type Period } from '../stats'

const { tracked, loading, error } = useTrackedJobs()
const applications = useApplicationsQuery()
const skips = useSkipsQuery()
const period = ref<Period>('all')

const stats = computed(() => applicationStats(
  applications.data.value ?? [],
  new Map(tracked.value.map(entry => [entry.job.id, entry.job])),
  period.value,
  new Date(),
  skips.data.value?.length ?? 0,
))
const words = computed(() => t.value.applications.statsPage)

const funnel = computed(() => {
  const all = stats.value.funnel[0]?.count ?? 0
  const applied = stats.value.funnel.find(row => row.stage === 'applied')?.count ?? 0
  const afterApplied = ['answered', 'interview', 'offer', 'accepted']
  return stats.value.funnel.map(row => ({
    ...row,
    label: words.value.stages[row.stage],
    of: all,
    share: afterApplied.includes(row.stage) && applied ? words.value.share(Math.round((100 * row.count) / applied)) : '',
  }))
})

const times = computed(() => [
  { key: 'answer', label: words.value.toAnswer, median: stats.value.toAnswer },
  { key: 'interview', label: words.value.toInterview, median: stats.value.toInterview },
])

const endings = computed(() => {
  const { endings } = stats.value
  return OUTCOMES.filter(outcome => endings.outcomes[outcome]).map(outcome => ({
    outcome,
    label: t.value.applications.outcomes[outcome],
    count: endings.outcomes[outcome],
    detail: outcome === 'rejected'
      ? `${words.value.rejectedBefore(endings.rejectedBeforeInterview)} · ${words.value.rejectedAfter(endings.rejectedAfterInterview)}`
      : outcome === 'no_reply'
        ? `${words.value.noReplyFollowed(endings.noReplyFollowedUp)} · ${words.value.noReplyNot(endings.noReplyNotFollowedUp)}`
        : '',
  }))
})

function groupLabel(dimension: Dimension, key: string) {
  switch (dimension) {
    case 'fit': return words.value.fits[key as 'high' | 'mid' | 'low']
    case 'level': return t.value.jobs.jobLevels[key as keyof typeof t.value.jobs.jobLevels]
    case 'work_mode': return t.value.jobs.workModes[key as keyof typeof t.value.jobs.workModes]
    default: return key === 'yes' ? words.value.yes : words.value.no
  }
}
const groups = computed(() => stats.value.groups.filter(item => item.groups.length).map(item => ({
  dimension: item.dimension,
  label: words.value.dimensions[item.dimension],
  groups: item.groups.map(group => ({
    ...group,
    label: groupLabel(item.dimension, group.key),
    enough: enough(group),
  })),
})))
</script>

<template>
  <div class="mx-auto flex w-full max-w-[960px] flex-col gap-6">
    <div class="flex flex-col gap-2">
      <UButton :to="{ name: 'crashr-applications' }" icon="i-lucide-arrow-left" :label="words.back" color="neutral" variant="link" class="self-start px-0" />
      <h1 class="m-0 text-[28px] leading-tight font-extrabold tracking-tight">{{ words.title }}</h1>
      <p class="m-0 text-[15px] leading-snug font-medium text-muted">{{ words.subtitle }}</p>
    </div>

    <div role="group" :aria-label="words.period" class="flex gap-1 self-start rounded-[12px] bg-muted p-0.5" data-test="stats-period">
      <UButton
        v-for="option in PERIODS"
        :key="option"
        :label="words.periods[option]"
        :aria-pressed="period === option"
        color="neutral"
        :variant="period === option ? 'solid' : 'ghost'"
        @click="period = option"
      />
    </div>

    <USkeleton v-if="loading" class="h-40 w-full rounded-[14px]" />
    <UAlert v-else-if="error" color="error" variant="subtle" :title="words.loadError" :description="t.applications.tryLater" />
    <p v-else-if="!stats.total" class="m-0 rounded-[14px] border border-default bg-elevated p-[22px] text-[15px] font-medium text-muted" data-test="stats-empty">
      {{ words.empty }}
    </p>
    <template v-else>
      <section class="flex flex-col gap-3 rounded-[16px] border border-default bg-elevated p-4" aria-labelledby="stats-funnel" data-test="stats-funnel">
        <h2 id="stats-funnel" class="m-0 text-base font-extrabold">{{ words.funnel }}</h2>
        <ol class="m-0 flex list-none flex-col gap-3 p-0">
          <li v-for="row in funnel" :key="row.stage" class="flex flex-col gap-1" :data-test="`funnel-${row.stage}`">
            <div class="flex flex-wrap items-baseline justify-between gap-2">
              <b class="text-sm">{{ row.label }}</b>
              <span class="text-sm font-bold text-toned">{{ row.count }}<template v-if="row.share"> · {{ row.share }}</template></span>
            </div>
            <CountBar :count="row.count" :of="row.of" />
          </li>
        </ol>
        <p v-if="stats.skipped" class="m-0 text-[13px] font-semibold text-muted" data-test="stats-skipped">{{ words.skipped(stats.skipped) }}</p>
      </section>

      <section class="flex flex-col gap-3 rounded-[16px] border border-default bg-elevated p-4" aria-labelledby="stats-times" data-test="stats-times">
        <h2 id="stats-times" class="m-0 text-base font-extrabold">{{ words.times }}</h2>
        <div class="grid grid-cols-1 gap-3 min-[600px]:grid-cols-2">
          <div v-for="item in times" :key="item.key" class="flex flex-col gap-0.5 rounded-[12px] bg-muted p-3" :data-test="`time-${item.key}`">
            <span class="text-[13px] font-bold text-muted">{{ item.label }}</span>
            <b class="text-xl font-extrabold">{{ item.median.days === null ? words.tooFew : words.days(item.median.days) }}</b>
            <span v-if="item.median.days !== null" class="text-xs font-semibold text-muted">{{ words.median(item.median.n) }}</span>
          </div>
        </div>
      </section>

      <section class="flex flex-col gap-3 rounded-[16px] border border-default bg-elevated p-4" aria-labelledby="stats-endings" data-test="stats-endings">
        <h2 id="stats-endings" class="m-0 text-base font-extrabold">{{ words.endings }}</h2>
        <p v-if="!endings.length" class="m-0 text-sm font-medium text-muted">{{ words.noEndings }}</p>
        <ul v-else class="m-0 flex list-none flex-col gap-3 p-0">
          <li v-for="row in endings" :key="row.outcome" class="flex flex-col gap-1" :data-test="`ending-${row.outcome}`">
            <div class="flex flex-wrap items-baseline justify-between gap-2">
              <b class="text-sm">{{ row.label }}</b>
              <span class="text-sm font-bold text-toned">{{ row.count }}</span>
            </div>
            <CountBar :count="row.count" :of="stats.endings.total" />
            <span v-if="row.detail" class="text-xs font-semibold text-muted">{{ row.detail }}</span>
          </li>
        </ul>
      </section>

      <section class="flex flex-col gap-3 rounded-[16px] border border-default bg-elevated p-4" aria-labelledby="stats-groups" data-test="stats-groups">
        <h2 id="stats-groups" class="m-0 text-base font-extrabold">{{ words.groups }}</h2>
        <p v-if="!groups.length" class="m-0 text-sm font-medium text-muted">{{ words.noGroups }}</p>
        <div v-for="item in groups" :key="item.dimension" class="flex flex-col gap-2" :data-test="`group-${item.dimension}`">
          <h3 class="m-0 text-[13px] font-extrabold tracking-wider text-muted uppercase">{{ item.label }}</h3>
          <ul class="m-0 flex list-none flex-col gap-2.5 p-0">
            <li v-for="group in item.groups" :key="group.key" class="flex flex-col gap-1">
              <div class="flex flex-wrap items-baseline justify-between gap-2">
                <b class="text-sm">{{ group.label }}</b>
                <span class="text-[13px] font-bold text-toned">
                  <template v-if="group.enough">{{ words.answered(group.answered, group.applied) }} · {{ words.interviewed(group.interviewed, group.applied) }}</template>
                  <template v-else>{{ words.tooFew }}</template>
                </span>
              </div>
              <CountBar v-if="group.enough" :count="group.answered" :of="group.applied" />
            </li>
          </ul>
        </div>
        <p v-if="stats.jobsGone" class="m-0 text-xs font-semibold text-muted">{{ words.jobsGone(stats.jobsGone) }}</p>
        <p class="m-0 text-xs font-semibold text-muted">{{ words.groupsNote }}</p>
      </section>
    </template>
  </div>
</template>
