<script setup lang="ts">
import { computed, ref } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import EmptyState from '@/features/common/components/EmptyState.vue'
import FilterChips from '@/features/common/components/FilterChips.vue'
import ListCard from '@/features/common/components/ListCard.vue'
import SectionCard from '@/features/common/components/SectionCard.vue'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import { formatDate, t } from '@/features/common/i18n'
import { shortDate, type Application } from '@/features/applications/api/applications.schema'
import type { Job } from '@/features/jobs/api/jobs.schema'
import type { Happening } from '../activity'

/** What happened to the person's applications, newest first, by month. */
const props = defineProps<{ happenings: Happening<{ job: Pick<Job, 'id' | 'title' | 'company'>, application: Application }>[] }>()

/** The rows shown before See all history. */
const FIRST = 10

type Filter = 'all' | 'applications' | 'interviews'
const filter = ref<Filter>('all')
const all = ref(false)
const words = computed(() => t.value.profile.history)

const ICONS = {
  saved: 'i-lucide-bookmark',
  cv_ready: 'i-lucide-file-text',
  applied: 'i-lucide-send',
  contacted: 'i-lucide-message-circle',
  interview: 'i-lucide-calendar',
  offer: 'i-lucide-party-popper',
  closed: 'i-lucide-circle-check',
}

const rows = computed(() => props.happenings.map(({ entry, moment }) => {
  const { job, application } = entry
  const words = t.value.applications
  const base = { at: moment.at, jobId: job.id, job: `${job.title} · ${job.company}`, date: shortDate(moment.at) }
  if (moment.kind === 'interview') {
    return { ...base, key: `i-${moment.interview.id}`, kind: 'interviews' as const, icon: ICONS.interview, title: words.panel.historyInterview(words.roundTitles[moment.interview.round], words.formats[moment.interview.format]) }
  }
  if (moment.kind === 'follow_up') {
    return { ...base, key: `f-${moment.followUp.id}`, kind: 'applications' as const, icon: 'i-lucide-reply', title: words.panel.historyFollowUp(words.channels[moment.followUp.channel]) }
  }
  const outcome = moment.status === 'closed' && application.outcome ? ` · ${words.outcomes[application.outcome]}` : ''
  return { ...base, key: `s-${job.id}-${moment.status}`, kind: 'applications' as const, icon: ICONS[moment.status], title: `${words.status[moment.status]}${outcome}` }
}))

const options = computed(() => (['all', 'applications', 'interviews'] as const).map(value => ({
  value,
  label: words.value.filters[value],
  count: rows.value.filter(row => value === 'all' || row.kind === value).length,
  test: `history-${value}`,
})))
const kept = computed(() => rows.value.filter(row => filter.value === 'all' || row.kind === filter.value))
const shown = computed(() => (all.value ? kept.value : kept.value.slice(0, FIRST)))
const months = computed(() => {
  const groups: { label: string, rows: typeof shown.value }[] = []
  for (const row of shown.value) {
    const label = formatDate(row.at, { month: 'long', year: 'numeric' })
    if (groups.at(-1)?.label === label) groups.at(-1)!.rows.push(row)
    else groups.push({ label, rows: [row] })
  }
  return groups
})
</script>

<template>
  <SectionCard :title="words.title" size="lg" data-test="profile-history">
    <EmptyState v-if="!rows.length" :message="words.empty" size="md" border="dashed">
      <template #action>
        <AppButton :to="{ name: 'crashr-jobs' }" :label="words.findJobs" class="self-start" />
      </template>
    </EmptyState>
    <template v-else>
      <FilterChips v-model="filter" :options="options" :label="words.show" size="sm" />
      <section v-for="month in months" :key="month.label" class="flex flex-col gap-2" :aria-label="month.label">
        <SectionLabel as="h3" class="px-1">{{ month.label }}</SectionLabel>
        <ListCard>
          <li v-for="row in month.rows" :key="row.key" class="flex items-center gap-3" data-test="history-row">
            <span class="flex size-8 shrink-0 items-center justify-center rounded-lg bg-accented" :class="row.kind === 'interviews' ? 'text-warning' : 'text-crashr-400'">
              <UIcon :name="row.icon" class="size-4" />
            </span>
            <div class="flex min-w-0 flex-1 flex-col gap-0.5">
              <b class="truncate text-sm font-extrabold">{{ row.title }}</b>
              <RouterLink :to="{ name: 'crashr-job', params: { id: row.jobId } }" class="truncate text-[13px] font-semibold text-muted hover:underline">{{ row.job }}</RouterLink>
            </div>
            <span class="flex-none text-xs font-bold text-dimmed">{{ row.date }}</span>
          </li>
        </ListCard>
      </section>
      <AppButton v-if="!all && kept.length > FIRST" kind="link" :label="words.seeAll" class="self-start px-0" @click="all = true" />
    </template>
  </SectionCard>
</template>
