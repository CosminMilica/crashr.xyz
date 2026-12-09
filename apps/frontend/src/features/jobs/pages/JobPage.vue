<script setup lang="ts">
import { computed } from 'vue'
import { atLeast } from '@/features/applications/api/applications.schema'
import { useApplicationMutations, useApplicationStatuses } from '@/features/applications/composables/useApplications'
import { t } from '@/features/common/i18n'
import BackButton from '@/features/common/components/BackButton.vue'
import KeywordChips from '@/features/common/components/KeywordChips.vue'
import ScoreTile from '@/features/common/components/ScoreTile.vue'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import { matchingSkills } from '@/features/profile/skills'
import FitBreakdown from '../components/FitBreakdown.vue'
import FitVerdict from '../components/FitVerdict.vue'
import FollowCompanyCard from '../components/FollowCompanyCard.vue'
import { analyzeImported, useJobQuery } from '../composables/useJobs'
import { fitReasons, scoreJob } from '../fit'
import { lookFor, matchBasis, matchNotes, personOf, placeOf, sourceLine, tagline } from '../match'

const props = defineProps<{ id: string }>()
const { data: job, isPending, isError } = useJobQuery(() => props.id)
const profile = useProfileQuery()
const { statuses } = useApplicationStatuses()
const { setStatus, remove } = useApplicationMutations()

const person = computed(() => (profile.data.value ? personOf(profile.data.value) : undefined))
const match = computed(() => (job.value ? scoreJob(job.value, profile.data.value ? matchingSkills(profile.data.value) : [], person.value) : null))
const reasons = computed(() => (job.value && match.value ? fitReasons(job.value, match.value, person.value ?? {}) : []))
const status = computed(() => statuses.value.get(props.id))
const lists = computed(() => (job.value
  ? [
      { title: t.value.jobs.jobPage.whatYouWillDo, items: job.value.responsibilities },
      { title: t.value.jobs.jobPage.lookFor, items: job.value.qualifications.length ? job.value.qualifications : lookFor(job.value) },
      { title: t.value.jobs.jobPage.niceToHave, items: job.value.qualifications.length ? job.value.bonuses : [] },
      { title: t.value.jobs.jobPage.perks, items: job.value.perks },
    ].filter(list => list.items.length)
  : []))
const prepareLabel = computed(() => (atLeast(status.value, 'cv_ready') ? t.value.jobs.jobPage.prepareNew : t.value.jobs.jobPage.prepare))

function toggleSave() {
  if (status.value === 'saved') remove.mutate(props.id)
  else if (!status.value) {
    setStatus.mutate({ jobId: props.id, status: 'saved', seen: match.value ? { score: match.value.score, fit: match.value.fit } : undefined })
    if (job.value) analyzeImported(job.value)
  }
}
</script>

<template>
  <div class="mx-auto w-full max-w-[1080px]">
    <USkeleton v-if="isPending" class="h-64 w-full" />
    <UAlert v-else-if="isError || !job" color="error" variant="subtle" :title="t.jobs.jobPage.notFound" />
    <div v-else class="flex flex-col gap-4 min-[900px]:grid min-[900px]:grid-cols-[minmax(0,1fr)_340px] min-[900px]:items-start min-[900px]:gap-x-12">
      <BackButton :fallback="{ name: 'crashr-saved' }" class="min-[900px]:col-span-2" />
      <div class="-mt-2.5 flex flex-col gap-1.5 min-[900px]:col-start-1">
        <h1 class="m-0 text-[28px] leading-tight font-extrabold tracking-tight">{{ job.title }}</h1>
        <p class="m-0 text-base font-medium text-muted">{{ [job.company, placeOf(job)].filter(Boolean).join(' · ') }}</p>
        <p class="m-0 text-[13px] font-bold">{{ [sourceLine(job), tagline(job)].filter(Boolean).join(' · ') }}</p>
        <UAlert v-if="job.closed_at" color="neutral" variant="subtle" icon="i-lucide-archive" :title="t.jobs.jobPage.closed" data-test="closed" />
        <a v-if="job.url" :href="job.url" target="_blank" rel="noopener noreferrer" class="self-start text-[13px] font-bold text-crashr-400 underline-offset-2 hover:underline">{{ t.jobs.jobPage.original }}</a>
        <FollowCompanyCard v-if="job.added_by_me && job.url" :job="job" class="mt-1.5" />
      </div>

      <aside class="contents min-[900px]:sticky min-[900px]:top-0 min-[900px]:col-start-2 min-[900px]:row-span-2 min-[900px]:row-start-2 min-[900px]:flex min-[900px]:flex-col min-[900px]:gap-4" :aria-label="t.jobs.jobPage.yourMatch">
        <div v-if="match" class="flex flex-col gap-3 rounded-[14px] bg-accented p-4">
          <div class="flex items-center gap-3.5">
            <ScoreTile :fit="match.fit" :rough="match.rough" label />
            <span class="text-[15px] leading-snug font-bold">{{ match.verdict }}</span>
          </div>
          <FitVerdict :job-id="job.id" :fit="match.fit" :reasons="reasons" />
          <p v-for="note in matchNotes(match)" :key="note" class="m-0 text-sm font-semibold text-warning" data-test="match-note">{{ note }}</p>
          <KeywordChips :matched="match.matched" :related="match.related" :missing="match.missing" size="md" />
          <p v-if="matchBasis(match)" data-test="match-basis" class="m-0 text-xs text-muted">{{ matchBasis(match) }}</p>
          <p v-if="job.requirements_from === 'analysis'" data-test="requirements-from" class="m-0 text-xs text-muted">{{ t.jobs.jobPage.fromClaude }}</p>
          <FitBreakdown :fit="match" :score="match.score" />
        </div>
        <div class="order-last flex flex-col gap-2.5 min-[900px]:order-none">
          <UButton :to="{ name: 'crashr-prep', params: { id: job.id } }" :label="prepareLabel" size="lg" block class="justify-center" />
          <UButton
            v-if="!status || status === 'saved'"
            :label="status === 'saved' ? t.jobs.jobPage.savedRemove : t.jobs.jobPage.saveForLater"
            color="neutral"
            variant="outline"
            size="lg"
            block
            class="justify-center"
            @click="toggleSave"
          />
        </div>
      </aside>

      <div class="flex flex-col gap-4 min-[900px]:col-start-1">
        <section v-if="job.about" class="flex flex-col gap-2">
          <SectionLabel>{{ t.jobs.jobPage.aboutRole }}</SectionLabel>
          <p class="m-0 text-base leading-relaxed font-medium">{{ job.about }}</p>
        </section>
        <section v-for="list in lists" :key="list.title" class="flex flex-col gap-2">
          <SectionLabel>{{ list.title }}</SectionLabel>
          <ul class="flex flex-col gap-2">
            <li v-for="item in list.items" :key="item" class="flex gap-2.5 text-base leading-normal font-medium">
              <span aria-hidden="true" class="font-extrabold">·</span><span>{{ item }}</span>
            </li>
          </ul>
        </section>
        <section v-if="job.about_company" class="flex flex-col gap-2">
          <SectionLabel>{{ t.jobs.jobPage.about(job.company) }}</SectionLabel>
          <p class="m-0 text-[15px] leading-relaxed font-medium text-toned">{{ job.about_company }}</p>
        </section>
      </div>
    </div>
  </div>
</template>
