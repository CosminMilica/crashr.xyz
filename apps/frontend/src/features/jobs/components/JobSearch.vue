<script setup lang="ts">
/** Finding jobs: filters, then the swipe deck. */
import SegmentedControl from '@/features/common/components/SegmentedControl.vue'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import AppButton from '@/features/common/components/AppButton.vue'
import PageHeader from '@/features/common/components/PageHeader.vue'
import LoadState from '@/features/common/components/LoadState.vue'
import { useApplicationMutations } from '@/features/applications/composables/useApplications'
import { t } from '@/features/common/i18n'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import type { Domain } from '@/features/profile/api/profile.schema'
import JobFilters from './JobFilters.vue'
import JobFilterBar from './JobFilterBar.vue'
import JobGrid from './JobGrid.vue'
import SwipeDeck from './SwipeDeck.vue'
import { useDeck, type Decision, type ScoredJob } from '../composables/useDeck'
import { analyzeImported } from '../composables/useJobs'
import { useJobSearchStore } from '../stores/search'

const UNDO_MS = 3500
const views = computed(() => [
  { value: 'grid' as const, label: t.value.jobs.search.grid, icon: 'i-lucide-layout-grid', iconOnly: true },
  { value: 'swipe' as const, label: t.value.jobs.search.swipe, icon: 'i-lucide-layers', iconOnly: true },
])
const router = useRouter()
const search = useJobSearchStore()
const { deck, companies, beyond, loading, error } = useDeck()
const profile = useProfileQuery()
watch([() => profile.data.value, () => search.stage], ([person, stage]) => {
  if (!person) return
  search.country = person.country.trim()
  search.domains = person.domains as Domain[]
  search.threshold = person.fit_threshold
  if (stage === 'filters') search.prefill(person)
}, { immediate: true })
const { setStatus, remove, skip, unskip, clearSkips } = useApplicationMutations()
const last = ref<{ job: ScoredJob, decision: 'save' | 'skip' } | null>(null)
let timer: number | undefined

const toast = computed(() => (last.value ? t.value.jobs.search[last.value.decision === 'save' ? 'saved' : 'skipped'](last.value.job.title) : ''))
// A view this device remembered from before the grid (the list) shows as the grid.
const shownView = computed(() => (search.view === 'swipe' ? 'swipe' : 'grid'))
const results = computed(() => [
  t.value.jobs.search.left(deck.value.length),
  beyond.value ? t.value.jobs.search.beyond(beyond.value.sent, beyond.value.total) : '',
].filter(Boolean).join(', '))

function remember(job: ScoredJob, decision: 'save' | 'skip') {
  window.clearTimeout(timer)
  last.value = { job, decision }
  timer = window.setTimeout(() => {
    if (last.value?.job.id === job.id) last.value = null
  }, UNDO_MS)
}

function onDecide(decision: Decision, job: ScoredJob) {
  if (decision === 'skip') {
    skip.mutate({ jobId: job.id, seen: { score: job.score, fit: job.fit } })
    remember(job, 'skip')
    return
  }
  setStatus.mutate({ jobId: job.id, status: 'saved', seen: { score: job.score, fit: job.fit } })
  analyzeImported(job)
  if (decision === 'save') remember(job, 'save')
  else router.push({ name: 'crashr-prep', params: { id: job.id } })
}

function undo() {
  const decision = last.value
  if (!decision) return
  last.value = null
  if (decision.decision === 'save') remove.mutate(decision.job.id)
  else unskip.mutate(decision.job.id)
}

// Switching views keeps the filters in use and goes on to the jobs.
function setView(view: 'grid' | 'swipe') {
  search.view = view
  search.stage = 'deck'
}

function show() {
  last.value = null
  search.stage = 'deck'
}

onBeforeUnmount(() => window.clearTimeout(timer))
</script>

<template>
  <JobFilters v-if="shownView === 'swipe' && search.stage === 'filters'" :count="deck.length" :companies="companies" @show="show" />
  <div v-else class="mx-auto flex h-full w-full flex-col gap-2.5" :class="search.view === 'swipe' ? 'min-h-[560px] max-w-[560px]' : ''">
    <PageHeader :title="shownView === 'grid' ? t.jobs.search.title : search.summary" :subtitle="results" :size="shownView === 'grid' ? 'md' : 'sm'" truncate>
      <template #actions>
        <RouterLink
          v-if="shownView === 'grid' && search.domains.length"
          :to="{ name: 'crashr-preferences' }"
          :aria-label="t.jobs.search.changeDomains"
          class="flex min-h-9 items-center gap-1.5 px-1 text-[13px] font-bold text-crashr-300 hover:underline"
          data-test="change-fields"
        >
          <UIcon name="i-lucide-sliders-horizontal" class="size-4" /><span class="hidden sm:inline">{{ t.jobs.search.changeDomains }}</span>
        </RouterLink>
        <SegmentedControl :model-value="shownView" :options="views" :label="t.jobs.search.view" size="sm" @update:model-value="setView" />
        <AppButton v-if="shownView === 'swipe'" :label="t.jobs.search.filters" @click="search.stage = 'filters'" />
      </template>
    </PageHeader>
    <JobFilterBar v-if="shownView === 'grid'" :companies="companies" />
    <LoadState :loading="loading && !error" :error="Boolean(error)" :error-title="t.jobs.search.loadFailed">
      <template #loading><USkeleton class="min-h-[360px] flex-1 rounded-[14px]" /></template>
      <JobGrid
        v-if="shownView === 'grid'"
        :deck="deck"
        :toast="toast"
        @decide="onDecide"
        @details="job => router.push({ name: 'crashr-job', params: { id: job.id } })"
        @undo="undo"
        @change-filters="search.reset()"
        @reset-skipped="clearSkips.mutate()"
      />
      <SwipeDeck
        v-else
        :deck="deck"
        :toast="toast"
        @decide="onDecide"
        @details="job => router.push({ name: 'crashr-job', params: { id: job.id } })"
        @undo="undo"
        @change-filters="search.stage = 'filters'"
        @reset-skipped="clearSkips.mutate()"
      />
    </LoadState>
  </div>
</template>
