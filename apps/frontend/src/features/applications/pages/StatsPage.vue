<script setup lang="ts">
import { computed, ref } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import EmptyState from '@/features/common/components/EmptyState.vue'
import LoadState from '@/features/common/components/LoadState.vue'
import PageHeader from '@/features/common/components/PageHeader.vue'
import SectionCard from '@/features/common/components/SectionCard.vue'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import SegmentedControl from '@/features/common/components/SegmentedControl.vue'
import StatTile from '@/features/common/components/StatTile.vue'
import { t } from '@/features/common/i18n'
import { OUTCOMES } from '../api/applications.schema'
import CountBar from '../components/CountBar.vue'
import { useApplicationsQuery, useSkipsQuery } from '../composables/useApplications'
import { useTrackedJobs } from '../composables/useTrackedJobs'
import { PERIODS, SETTLE_DAYS, applicationStats, enough, type Dimension, type Period } from '../stats'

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
  <div class="flex w-full flex-col gap-6">
    <div class="flex flex-col gap-2">
      <AppButton kind="link" :to="{ name: 'crashr-applications' }" icon="i-lucide-arrow-left" :label="words.back" class="self-start px-0" />
      <PageHeader :title="words.title" :subtitle="words.subtitle" />
    </div>

    <SegmentedControl v-model="period" :options="PERIODS.map(option => ({ value: option, label: words.periods[option] }))" :label="words.period" data-test="stats-period" />

    <LoadState :loading="loading" :error="Boolean(error)" :error-title="words.loadError" :error-description="t.applications.tryLater">
      <EmptyState v-if="!stats.total" :message="words.empty" data-test="stats-empty" />
      <template v-else>
        <SectionCard aria-labelledby="stats-funnel" data-test="stats-funnel">
          <template #title><span id="stats-funnel">{{ words.funnel }}</span></template>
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
        </SectionCard>

        <SectionCard aria-labelledby="stats-times" data-test="stats-times">
          <template #title><span id="stats-times">{{ words.times }}</span></template>
          <dl class="m-0 grid grid-cols-1 gap-3 min-[600px]:grid-cols-2">
            <StatTile
              v-for="item in times"
              :key="item.key"
              :label="item.label"
              :value="item.median.days === null ? words.tooFew : words.days(item.median.days)"
              :hint="item.median.days === null ? undefined : words.median(item.median.n)"
              size="sm"
              :data-test="`time-${item.key}`"
            />
          </dl>
        </SectionCard>

        <SectionCard aria-labelledby="stats-endings" data-test="stats-endings">
          <template #title><span id="stats-endings">{{ words.endings }}</span></template>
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
        </SectionCard>

        <SectionCard aria-labelledby="stats-groups" data-test="stats-groups">
          <template #title><span id="stats-groups">{{ words.groups }}</span></template>
          <p v-if="!groups.length" class="m-0 text-sm font-medium text-muted">{{ words.noGroups }}</p>
          <div v-for="item in groups" :key="item.dimension" class="flex flex-col gap-2" :data-test="`group-${item.dimension}`">
            <SectionLabel as="h3">{{ item.label }}</SectionLabel>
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
          <p class="m-0 text-xs font-semibold text-muted">{{ words.groupsNote(SETTLE_DAYS) }}</p>
        </SectionCard>
      </template>
    </LoadState>
  </div>
</template>
