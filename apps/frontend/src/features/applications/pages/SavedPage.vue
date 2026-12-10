<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import AppBadge from '@/features/common/components/AppBadge.vue'
import AppButton from '@/features/common/components/AppButton.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import DataTable from '@/features/common/components/DataTable.vue'
import EmptyState from '@/features/common/components/EmptyState.vue'
import LoadState from '@/features/common/components/LoadState.vue'
import PageHeader from '@/features/common/components/PageHeader.vue'
import ProgressBar from '@/features/common/components/ProgressBar.vue'
import ScoreTile from '@/features/common/components/ScoreTile.vue'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import SegmentedControl from '@/features/common/components/SegmentedControl.vue'
import SkillChip from '@/features/common/components/SkillChip.vue'
import StatTile from '@/features/common/components/StatTile.vue'
import { formatDate, t } from '@/features/common/i18n'
import { byFit, DEFAULT_THRESHOLD, formatFit, reaches } from '@/features/jobs/fit'
import { placeOf } from '@/features/jobs/match'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import { useApplicationMutations } from '../composables/useApplications'
import { useTrackedJobs, type TrackedJob } from '../composables/useTrackedJobs'

type Sort = 'match' | 'newest'
const MISSING_SHOWN = 3

const router = useRouter()
const sort = ref<Sort>('match')
const { tracked, loading, error } = useTrackedJobs()
const { remove } = useApplicationMutations()
const profile = useProfileQuery()
const words = computed(() => t.value.applications.savedPage)
const bar = computed(() => profile.data.value?.fit_threshold ?? DEFAULT_THRESHOLD)

// The service lists the newest first; the best match puts the highest fit first and the jobs not scored last.
const saved = computed(() => {
  const entries = tracked.value.filter(entry => entry.status === 'saved')
  return sort.value === 'match' ? [...entries].sort(byFit) : entries
})
const above = computed(() => saved.value.filter(entry => reaches(entry.fit, bar.value)).length)

/** The skills most saved jobs miss, with how many miss each. */
const gaps = computed(() => {
  const counts = new Map<string, number>()
  for (const entry of saved.value) for (const skill of entry.missing) counts.set(skill, (counts.get(skill) ?? 0) + 1)
  return [...counts].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).slice(0, 4)
})

const sorts = computed(() => (['match', 'newest'] as const).map(value => ({ value, label: words.value.sorts[value] })))
const columns = computed(() => [
  { key: 'fit', label: words.value.columns.fit, width: '3rem' },
  { key: 'job', label: words.value.columns.job, width: 'minmax(0,2.2fr)' },
  { key: 'where', label: words.value.columns.where, width: 'minmax(0,1fr)', narrow: 'hide' as const },
  { key: 'musts', label: words.value.columns.musts, width: 'minmax(0,1.8fr)', narrow: 'full' as const },
  { key: 'saved', label: words.value.columns.saved, width: '4.5rem', narrow: 'hide' as const },
  { key: 'actions', label: '', width: 'auto', narrow: 'full' as const, align: 'end' as const },
])

function musts(entry: TrackedJob) {
  const all = entry.job.must_have
  const had = all.filter(item => entry.matched.includes(item)).length
  return { had, all: all.length, percent: all.length ? Math.round((100 * had) / all.length) : 0 }
}
const savedOn = (entry: TrackedJob) => (entry.application.created_at ? formatDate(new Date(entry.application.created_at), { day: 'numeric', month: 'short' }) : '')
const prepare = (id: string) => router.push({ name: 'crashr-prep', params: { id } })
</script>

<template>
  <div class="flex w-full flex-col gap-5">
    <PageHeader :title="words.title" :subtitle="words.subtitle">
      <template v-if="saved.length > 1" #actions>
        <SegmentedControl v-model="sort" :options="sorts" :label="words.sort" size="sm" />
      </template>
    </PageHeader>

    <LoadState :loading="loading" :error="Boolean(error)" :error-title="words.loadError" :error-description="t.applications.tryLater">
      <template v-if="saved.length">
        <dl class="m-0 grid grid-cols-1 gap-3 min-[800px]:grid-cols-[auto_auto_minmax(0,1fr)]" data-test="saved-summary">
          <StatTile :value="saved.length" :label="words.statSaved" layout="row" />
          <StatTile :value="above" :label="words.statAbove(formatFit(bar))" layout="row" tone="accent" />
          <AppCard padding="sm" class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2 px-4">
            <dt><SectionLabel as="span">{{ words.mostMissing }}</SectionLabel></dt>
            <dd class="m-0 flex flex-wrap gap-1.5">
              <SkillChip v-for="[skill, n] in gaps" :key="skill" :skill="skill" kind="missing" size="sm" :count="words.inJobs(n)" />
              <span v-if="!gaps.length" class="text-sm font-semibold text-success">{{ words.allCovered }}</span>
            </dd>
            <AppButton :to="{ name: 'crashr-skills' }" :label="words.seeGaps" kind="link" size="sm" trailing-icon="i-lucide-arrow-right" class="ms-auto" />
          </AppCard>
        </dl>

        <DataTable :columns="columns" :rows="saved" :row-key="entry => entry.job.id" :label="words.title" row-test="saved-job">
          <template #fit="{ row }">
            <ScoreTile :fit="row.fit" :rough="row.rough" size="xs" :tone="reaches(row.fit, bar) ? 'above' : 'below'" />
          </template>
          <template #job="{ row }">
            <div class="flex min-w-0 flex-col">
              <span class="flex min-w-0 items-center gap-2">
                <RouterLink :to="{ name: 'crashr-job', params: { id: row.job.id } }" class="truncate text-[15px] font-extrabold text-highlighted hover:underline" data-test="title">{{ row.job.title }}</RouterLink>
                <AppBadge v-if="row.job.closed_at" :label="words.closedAd" />
              </span>
              <span class="truncate text-[13px] font-semibold text-muted">{{ row.job.company }}</span>
            </div>
          </template>
          <template #where="{ row }">
            <span class="block truncate text-[13px] font-semibold text-toned">{{ placeOf(row.job) }}</span>
          </template>
          <template #musts="{ row }">
            <div class="flex min-w-0 items-center gap-2.5">
              <span class="flex w-14 flex-none flex-col gap-1">
                <span class="text-xs font-extrabold text-toned"><span aria-hidden="true">{{ words.mustCount(musts(row).had, musts(row).all) }}</span><span class="sr-only">{{ words.mustAria(musts(row).had, musts(row).all) }}</span></span>
                <ProgressBar :value="musts(row).percent" :label="words.columns.musts" size="xs" :tone="reaches(row.fit, bar) ? 'accent' : 'muted'" />
              </span>
              <span class="flex min-w-0 flex-wrap gap-1" data-test="missing">
                <SkillChip v-for="skill in row.missing.slice(0, MISSING_SHOWN)" :key="skill" :skill="skill" kind="missing" size="sm" :prefix="words.missingPrefix" />
                <span v-if="row.missing.length > MISSING_SHOWN" class="self-center text-xs font-bold text-dimmed">{{ words.more(row.missing.length - MISSING_SHOWN) }}</span>
              </span>
            </div>
          </template>
          <template #saved="{ row }">
            <span class="text-[13px] font-semibold text-muted" data-test="since">{{ savedOn(row) }}</span>
          </template>
          <template #actions="{ row }">
            <div class="flex items-center gap-1">
              <AppButton :label="words.prepareCv" size="sm" :kind="reaches(row.fit, bar) ? 'primary' : 'secondary'" @click="prepare(row.job.id)" />
              <AppButton :to="{ name: 'crashr-job', params: { id: row.job.id } }" :label="t.applications.details" size="sm" kind="ghost" />
              <AppButton icon="i-lucide-trash-2" :aria-label="words.remove" size="sm" kind="ghost" @click="remove.mutate(row.job.id)" />
            </div>
          </template>
        </DataTable>
      </template>
      <EmptyState v-else :message="tracked.length ? words.allHaveCv : words.nothingSaved">
        <template #action>
          <AppButton :to="{ name: 'crashr-job-add', query: { from: 'saved' } }" icon="i-lucide-plus" :label="t.applications.addJob" kind="primary" size="lg" block />
        </template>
      </EmptyState>
    </LoadState>
  </div>
</template>
