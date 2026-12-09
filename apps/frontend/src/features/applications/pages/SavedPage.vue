<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import ScoreTile from '@/features/common/components/ScoreTile.vue'
import { t } from '@/features/common/i18n'
import { placeOf } from '@/features/jobs/match'
import { useApplicationMutations } from '../composables/useApplications'
import { useTrackedJobs } from '../composables/useTrackedJobs'

const SORTS = ['match', 'newest'] as const

const router = useRouter()
const sort = ref<(typeof SORTS)[number]>('match')
const { tracked, loading, error } = useTrackedJobs()
const { remove } = useApplicationMutations()

// The service lists the newest first; the best match puts the highest fit first.
const saved = computed(() => {
  const entries = tracked.value.filter(entry => entry.status === 'saved')
  return sort.value === 'match' ? [...entries].sort((a, b) => b.fit - a.fit || b.score - a.score) : entries
})

/** "Missing: GraphQL · Close: Argo CD", or that every keyword is covered. */
function keywordLine(entry: { missing: string[], related: { skill: string }[] }) {
  const words = t.value.applications.savedPage
  const parts = [
    entry.missing.length ? words.missing(entry.missing.join(', ')) : '',
    entry.related.length ? words.close(entry.related.map(item => item.skill).join(', ')) : '',
  ].filter(Boolean)
  return parts.length ? parts.join(' · ') : words.allCovered
}
</script>

<template>
  <div class="mx-auto flex w-full max-w-[1080px] flex-col gap-4">
    <div class="flex flex-wrap items-end justify-between gap-3">
      <div class="flex flex-col gap-1">
        <h1 class="m-0 text-[28px] leading-tight font-extrabold tracking-tight">{{ t.applications.savedPage.title }}</h1>
        <p class="m-0 text-[15px] leading-snug font-medium text-muted">{{ t.applications.savedPage.subtitle }}</p>
      </div>
      <div v-if="saved.length > 1" role="group" :aria-label="t.applications.savedPage.sort" class="flex gap-0.5 rounded-[10px] bg-accented p-0.5">
        <UButton
          v-for="option in SORTS"
          :key="option"
          :label="t.applications.savedPage.sorts[option]"
          :aria-pressed="sort === option"
          size="sm"
          color="neutral"
          :variant="sort === option ? 'solid' : 'ghost'"
          @click="sort = option"
        />
      </div>
    </div>

    <USkeleton v-if="loading" class="h-40 w-full rounded-[14px]" />
    <UAlert v-else-if="error" color="error" variant="subtle" :title="t.applications.savedPage.loadError" :description="t.applications.tryLater" />
    <ul v-else-if="saved.length" class="grid grid-cols-1 gap-3.5 sm:grid-cols-2 min-[900px]:grid-cols-[repeat(auto-fill,minmax(320px,1fr))]">
      <li v-for="entry in saved" :key="entry.job.id" class="flex flex-col gap-3 rounded-[14px] border border-default bg-elevated p-4" data-test="saved-job">
        <div class="flex items-start gap-3">
          <span class="flex min-w-0 flex-1 flex-col gap-0.5">
            <h2 class="m-0 text-[17px] leading-tight font-extrabold">{{ entry.job.title }}</h2>
            <span class="text-sm font-medium text-muted">{{ [entry.job.company, placeOf(entry.job)].filter(Boolean).join(' · ') }}</span>
            <span v-if="entry.since" class="text-xs font-medium text-dimmed" data-test="since">{{ entry.since }}</span>
          </span>
          <ScoreTile :fit="entry.fit" :rough="entry.rough" size="sm" />
        </div>
        <p class="m-0 text-[13px] font-medium text-muted">{{ keywordLine(entry) }}</p>
        <div class="mt-auto flex items-center gap-2">
          <UButton :label="t.applications.savedPage.prepareCv" block class="flex-1 justify-center" @click="router.push({ name: 'crashr-prep', params: { id: entry.job.id } })" />
          <UButton :to="{ name: 'crashr-job', params: { id: entry.job.id } }" :label="t.applications.details" color="neutral" variant="outline" />
          <UButton icon="i-lucide-x" :aria-label="t.applications.savedPage.remove" color="neutral" variant="outline" @click="remove.mutate(entry.job.id)" />
        </div>
      </li>
    </ul>
    <div v-else class="flex flex-col gap-2.5 rounded-[14px] border border-default bg-elevated p-[22px]">
      <p class="m-0 text-[15px] leading-normal font-medium text-muted">
        {{ tracked.length ? t.applications.savedPage.allHaveCv : t.applications.savedPage.nothingSaved }}
      </p>
      <UButton :to="{ name: 'crashr-job-add', query: { from: 'saved' } }" icon="i-lucide-plus" :label="t.applications.addJob" size="lg" block class="justify-center" />
    </div>
  </div>
</template>
