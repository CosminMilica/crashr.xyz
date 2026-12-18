<script setup lang="ts">
import AppCard from '@/features/common/components/AppCard.vue'
import AppAlert from '@/features/common/components/AppAlert.vue'
import AppBadge from '@/features/common/components/AppBadge.vue'
import { computed, ref } from 'vue'
import { atLeast } from '@/features/applications/api/applications.schema'
import { useApplicationMutations, useApplicationStatuses } from '@/features/applications/composables/useApplications'
import { t } from '@/features/common/i18n'
import AppButton from '@/features/common/components/AppButton.vue'
import BackButton from '@/features/common/components/BackButton.vue'
import KeywordChips from '@/features/common/components/KeywordChips.vue'
import LoadState from '@/features/common/components/LoadState.vue'
import PageHeader from '@/features/common/components/PageHeader.vue'
import ScoreTile from '@/features/common/components/ScoreTile.vue'
import SectionCard from '@/features/common/components/SectionCard.vue'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import { matchingSkills } from '@/features/profile/skills'
import FitBreakdown from '../components/FitBreakdown.vue'
import FitVerdict from '../components/FitVerdict.vue'
import FollowCompanyCard from '../components/FollowCompanyCard.vue'
import { analyzeImported, useJobQuery } from '../composables/useJobs'
import { fitReasons, scoreJob, seenOf } from '../fit'
import { namesSkill, skillMarks } from '../marks'
import { jobFacts, lookFor, matchBasis, matchNotes, personOf, viaLine } from '../match'

/** How many items of a list show before "Show all". */
const SHOWN = 6

const props = defineProps<{ id: string }>()
const { data: job, isPending, isError } = useJobQuery(() => props.id)
const profile = useProfileQuery()
const { statuses } = useApplicationStatuses()
const { setStatus, remove } = useApplicationMutations()

const person = computed(() => (profile.data.value ? personOf(profile.data.value) : undefined))
const match = computed(() => (job.value ? scoreJob(job.value, profile.data.value ? matchingSkills(profile.data.value) : [], person.value) : null))
const reasons = computed(() => (job.value && match.value ? fitReasons(job.value, match.value, person.value ?? {}) : []))
const status = computed(() => statuses.value.get(props.id))
const skills = computed(() => match.value?.matched ?? [])
const facts = computed(() => (job.value ? jobFacts(job.value) : []))
const lists = computed(() => (job.value
  ? [
      { key: 'do', icon: 'i-lucide-briefcase', checks: false, title: t.value.jobs.jobPage.whatYouWillDo, items: job.value.responsibilities },
      { key: 'look', icon: 'i-lucide-list-checks', checks: true, title: t.value.jobs.jobPage.lookFor, items: job.value.qualifications.length ? job.value.qualifications : lookFor(job.value) },
      { key: 'nice', icon: 'i-lucide-sparkles', checks: true, title: t.value.jobs.jobPage.niceToHave, items: job.value.qualifications.length ? job.value.bonuses : [] },
      { key: 'perks', icon: 'i-lucide-gift', checks: false, title: t.value.jobs.jobPage.perks, items: job.value.perks },
    ].filter(list => list.items.length)
  : []))
const opened = ref(new Set<string>())

function shown(key: string, items: string[]) {
  return opened.value.has(key) ? items : items.slice(0, SHOWN)
}

function toggleList(key: string) {
  const next = new Set(opened.value)
  if (!next.delete(key)) next.add(key)
  opened.value = next
}
const prepareLabel = computed(() => (atLeast(status.value, 'cv_ready') ? t.value.jobs.jobPage.prepareNew : t.value.jobs.jobPage.prepare))

function toggleSave() {
  if (status.value === 'saved') remove.mutate(props.id)
  else if (!status.value) {
    setStatus.mutate({ jobId: props.id, status: 'saved', seen: match.value ? seenOf(match.value) : undefined })
    if (job.value) analyzeImported(job.value)
  }
}
</script>

<template>
  <div class="w-full">
    <LoadState :loading="isPending" :error="isError || !job" :error-title="t.jobs.jobPage.notFound" size="lg">
      <div v-if="job" class="flex flex-col gap-4 min-[900px]:grid min-[900px]:grid-cols-[minmax(0,1fr)_340px] min-[900px]:items-start min-[900px]:gap-x-12">
        <BackButton :fallback="{ name: 'crashr-saved' }" class="min-[900px]:col-span-2" />
        <PageHeader :title="job.title" :subtitle="job.company" class="-mt-2.5 min-[900px]:col-start-1">
          <ul class="m-0 flex list-none flex-wrap gap-2 p-0" :aria-label="t.jobs.jobPage.facts" data-test="facts">
            <li v-for="fact in facts" :key="fact.icon">
              <AppBadge :label="fact.label" :icon="fact.icon" size="md" variant="subtle" />
            </li>
          </ul>
          <p class="m-0 flex flex-wrap items-center gap-x-2 text-[13px] font-semibold text-muted">
            <span data-test="via">{{ viaLine(job) }}</span>
            <a v-if="job.url" :href="job.url" target="_blank" rel="noopener noreferrer" class="font-bold text-crashr-400 underline-offset-2 hover:underline">{{ t.jobs.jobPage.original }}</a>
          </p>
          <AppAlert v-if="job.closed_at" tone="neutral" icon="i-lucide-archive" :title="t.jobs.jobPage.closed" data-test="closed" />
          <FollowCompanyCard v-if="job.added_by_me && job.url" :job="job" class="mt-1.5" />
        </PageHeader>

        <aside class="contents min-[900px]:sticky min-[900px]:top-0 min-[900px]:col-start-2 min-[900px]:row-span-2 min-[900px]:row-start-2 min-[900px]:flex min-[900px]:flex-col min-[900px]:gap-4" :aria-label="t.jobs.jobPage.yourMatch">
          <AppCard v-if="match" tone="accented" class="flex flex-col gap-3">
            <div class="flex items-center gap-3.5">
              <ScoreTile :fit="match.fit" :rough="match.rough" label />
              <span class="text-[15px] leading-snug font-bold">{{ match.fit === null ? t.jobs.fit.notScoredVerdict : match.verdict }}</span>
            </div>
            <FitVerdict :job-id="job.id" :fit="match.fit" :reasons="reasons" />
            <p v-for="note in matchNotes(match)" :key="note" class="m-0 text-sm font-semibold text-warning" data-test="match-note">{{ note }}</p>
            <KeywordChips :matched="match.matched" :related="match.related" :missing="match.missing" size="lg" />
            <p v-if="matchBasis(match)" data-test="match-basis" class="m-0 text-xs text-muted">{{ matchBasis(match) }}</p>
            <p v-if="job.requirements_from === 'analysis'" data-test="requirements-from" class="m-0 text-xs text-muted">{{ t.jobs.jobPage.fromClaude }}</p>
            <FitBreakdown :fit="match" :score="match.score" />
          </AppCard>
          <div class="order-last flex flex-col gap-2.5 min-[900px]:order-none">
            <AppButton :to="{ name: 'crashr-prep', params: { id: job.id } }" :label="prepareLabel" kind="primary" size="lg" block />
            <AppButton
              v-if="!status || status === 'saved'"
              :label="status === 'saved' ? t.jobs.jobPage.savedRemove : t.jobs.jobPage.saveForLater"
              size="lg"
              block
              @click="toggleSave"
            />
          </div>
        </aside>

        <div class="flex flex-col gap-4 min-[900px]:col-start-1">
          <SectionCard v-if="job.about" :title="t.jobs.jobPage.aboutRole" icon="i-lucide-file-text">
            <p class="m-0 text-base leading-relaxed font-medium">
              <template v-for="(mark, index) in skillMarks(job.about, skills)" :key="index"><strong v-if="mark.skill" class="font-extrabold text-highlighted">{{ mark.text }}</strong><template v-else>{{ mark.text }}</template></template>
            </p>
          </SectionCard>
          <SectionCard v-for="list in lists" :key="list.key" :title="list.title" :icon="list.icon" :data-test="`list-${list.key}`">
            <ul class="m-0 flex list-none flex-col gap-2.5 p-0">
              <li v-for="item in shown(list.key, list.items)" :key="item" class="flex gap-2.5 text-base leading-normal font-medium">
                <UIcon v-if="list.checks && namesSkill(item, skills)" name="i-lucide-circle-check" class="mt-1 size-4 shrink-0 text-success" :aria-label="t.jobs.jobPage.youHave" data-test="have" />
                <span v-else aria-hidden="true" class="mt-2.5 size-1.5 shrink-0 rounded-full bg-crashr-400" />
                <span><template v-for="(mark, index) in skillMarks(item, skills)" :key="index"><strong v-if="mark.skill" class="font-extrabold text-highlighted">{{ mark.text }}</strong><template v-else>{{ mark.text }}</template></template></span>
              </li>
            </ul>
            <AppButton
              v-if="list.items.length > SHOWN"
              :label="opened.has(list.key) ? t.jobs.jobPage.showLess : t.jobs.jobPage.showAll(list.items.length)"
              :trailing-icon="opened.has(list.key) ? 'i-lucide-chevron-up' : 'i-lucide-chevron-down'"
              kind="accent-ghost"
              size="sm"
              class="self-start"
              @click="toggleList(list.key)"
            />
          </SectionCard>
          <SectionCard v-if="job.about_company" :title="t.jobs.jobPage.about(job.company)" icon="i-lucide-building-2">
            <p class="m-0 text-[15px] leading-relaxed font-medium text-toned">{{ job.about_company }}</p>
          </SectionCard>
        </div>
      </div>
    </LoadState>
  </div>
</template>
