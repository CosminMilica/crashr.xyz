<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import AppButton from '@/features/common/components/AppButton.vue'
import EmptyState from '@/features/common/components/EmptyState.vue'
import LoadState from '@/features/common/components/LoadState.vue'
import SectionCard from '@/features/common/components/SectionCard.vue'
import SkillChip from '@/features/common/components/SkillChip.vue'
import { t } from '@/features/common/i18n'
import type { FollowUpInput } from '@/features/applications/api/applications.schema'
import CountBar from '@/features/applications/components/CountBar.vue'
import FollowUpDialog from '@/features/applications/components/FollowUpDialog.vue'
import UpNext from '@/features/applications/components/UpNext.vue'
import { useApplicationMutations, useApplicationsQuery } from '@/features/applications/composables/useApplications'
import { useTrackedJobs } from '@/features/applications/composables/useTrackedJobs'
import { columnOf, followUpsAhead, upcoming } from '@/features/applications/stages'
import { applicationStats } from '@/features/applications/stats'
import { useProfileQuery } from '../composables/useProfile'
import { happenings, historyRow } from '../activity'
import ActivityGrid from '../components/ActivityGrid.vue'
import HistoryList from '../components/HistoryList.vue'
import ReadinessCard from '../components/ReadinessCard.vue'

/** The skills shown before "+N more". */
const SKILLS = 12
/** The rows of Up next on one page. */
const UP_NEXT = 4

const { data: profile, isPending, isError, refetch } = useProfileQuery()
const { tracked, loading, error } = useTrackedJobs()
const { addFollowUp } = useApplicationMutations()
const router = useRouter()
const words = computed(() => t.value.profile.summary)

const now = ref(new Date())
const clock = setInterval(() => { now.value = new Date() }, 60_000)
onBeforeUnmount(() => clearInterval(clock))

const all = useApplicationsQuery()
const applications = computed(() => all.data.value ?? [])
const stats = computed(() => applicationStats(applications.value, new Map(), 'all', now.value))
const recent = computed(() => applicationStats(applications.value, new Map(), '30', now.value))
const onBoard = computed(() => tracked.value.filter(entry => columnOf(entry.status) !== null))
const next = computed(() => upcoming(onBoard.value, now.value))
const followUps = computed(() => followUpsAhead(onBoard.value, now.value))
const ahead = computed(() => next.value.length + followUps.value.length)
const pages = computed(() => Math.max(1, Math.ceil(ahead.value / UP_NEXT)))
const wanted = ref(0)
const page = computed(() => Math.min(wanted.value, pages.value - 1))
const rows = computed(() => happenings(tracked.value, now.value).map(historyRow))

// A day picked on the grid shows that day of the history.
const day = ref<Date | null>(null)
async function pickDay(date: Date) {
  day.value = date
  await nextTick()
  document.querySelector('[data-test="profile-history"]')?.scrollIntoView?.({ behavior: 'smooth', block: 'start' })
}

const count = (stage: string, of = stats.value) => of.funnel.find(row => row.stage === stage)?.count ?? 0
const tiles = computed(() => {
  const sent = count('applied')
  return [
    { key: 'sent', label: words.value.sent, value: sent, hint: words.value.sentRecently(count('applied', recent.value)) },
    { key: 'answered', label: words.value.answered, value: count('answered'), hint: sent ? words.value.answeredShare(Math.round((100 * count('answered')) / sent)) : undefined },
    { key: 'interviews', label: words.value.interviews, value: count('interview'), hint: words.value.comingUp(next.value.length) },
    { key: 'offers', label: words.value.offers, value: count('offer'), hint: undefined },
  ]
})
const funnel = computed(() => stats.value.funnel.map(row => ({ ...row, label: t.value.applications.statsPage.stages[row.stage] })))

const follow = reactive({ open: false, jobId: '', saving: false, error: '' })
const followEntry = computed(() => tracked.value.find(entry => entry.job.id === follow.jobId))
function askFollowUp(jobId: string) {
  Object.assign(follow, { open: true, jobId, error: '' })
}
async function followedUp(input: FollowUpInput) {
  follow.saving = true
  follow.error = ''
  try {
    await addFollowUp.mutateAsync({ jobId: follow.jobId, input })
    follow.open = false
  }
  catch {
    follow.error = t.value.applications.followUpDialog.saveError
  }
  finally {
    follow.saving = false
  }
}
</script>

<template>
  <div class="flex w-full flex-col gap-4">
    <LoadState
      :loading="isPending"
      :error="isError || !profile"
      :error-title="t.profile.page.loadError"
      :error-description="t.profile.page.loadErrorHint"
      :retry-label="t.common.actions.retry"
      @retry="refetch()"
    >
      <template #loading>
        <div class="flex flex-col gap-3" aria-busy="true">
          <USkeleton class="h-40 w-full rounded-[14px]" />
          <USkeleton class="h-24 w-full rounded-[14px]" />
        </div>
      </template>
      <template v-if="profile">
        <ReadinessCard :profile="profile">
          <template #actions>
            <AppButton kind="primary" icon="i-lucide-pencil" :to="{ name: 'crashr-profile-details' }" :label="words.editDetails" size="sm" />
          </template>
          <template #side>
            <USkeleton v-if="loading" class="h-16 w-full" />
            <dl v-else-if="!error" class="m-0 grid grid-cols-2 gap-x-6 gap-y-4 min-[600px]:grid-cols-4" data-test="summary-stats">
              <div v-for="tile in tiles" :key="tile.key" class="flex min-w-0 flex-col gap-1">
                <dt class="truncate text-xs font-bold text-muted">{{ tile.label }}</dt>
                <dd class="m-0 flex flex-col gap-0.5">
                  <span class="text-[28px] leading-none font-extrabold tabular-nums">{{ tile.value }}</span>
                  <span v-if="tile.hint" class="truncate text-xs font-medium text-muted" :title="tile.hint">{{ tile.hint }}</span>
                </dd>
              </div>
            </dl>
          </template>
        </ReadinessCard>

        <LoadState :loading="loading" :error="Boolean(error)" :error-title="t.applications.applicationsPage.loadError" :error-description="t.applications.tryLater">
          <div class="grid grid-cols-1 gap-4 min-[1000px]:grid-cols-[minmax(0,1fr)_22rem]">
            <ActivityGrid :rows="rows" :now="now" @pick="pickDay" />
            <div class="flex min-w-0 flex-col gap-3">
              <UpNext
                v-if="ahead"
                :items="next"
                :follow-ups="followUps"
                :now="now"
                :from="page * UP_NEXT"
                :limit="UP_NEXT"
                layout="list"
                @open="id => router.push({ name: 'crashr-job', params: { id } })"
                @follow-up="askFollowUp"
              />
              <EmptyState v-else :message="words.nothingNext" size="md" data-test="summary-nothing-next" />
              <div v-if="pages > 1" class="mt-auto flex items-center justify-center gap-1" data-test="up-next-pager">
                <AppButton kind="ghost" size="sm" icon="i-lucide-chevron-left" :aria-label="words.previous" :disabled="page === 0" @click="wanted = page - 1" />
                <span class="min-w-20 text-center text-xs font-bold text-muted tabular-nums" aria-live="polite">{{ words.page(page * UP_NEXT + 1, Math.min(ahead, (page + 1) * UP_NEXT), ahead) }}</span>
                <AppButton kind="ghost" size="sm" icon="i-lucide-chevron-right" :aria-label="words.next" :disabled="page === pages - 1" @click="wanted = page + 1" />
              </div>
            </div>
            <SectionCard v-if="stats.total" :title="words.funnel" size="lg" data-test="summary-funnel">
              <template #actions>
                <AppButton kind="link" :to="{ name: 'crashr-stats' }" :label="words.seeStats" class="px-0" />
              </template>
              <ol class="m-0 flex list-none flex-col gap-2.5 p-0">
                <li v-for="row in funnel" :key="row.stage" class="grid grid-cols-[6.5rem_minmax(0,1fr)_2.5rem] items-center gap-3">
                  <span class="text-sm font-bold text-toned">{{ row.label }}</span>
                  <CountBar :count="row.count" :of="stats.total" />
                  <b class="text-end text-[15px] tabular-nums">{{ row.count }}</b>
                </li>
              </ol>
            </SectionCard>
            <SectionCard :title="words.bring" size="lg" class="min-[1000px]:col-start-2" data-test="summary-bring">
              <ul v-if="profile.skills.length" class="m-0 flex list-none flex-wrap gap-1.5 p-0">
                <li v-for="skill in profile.skills.slice(0, SKILLS)" :key="skill"><SkillChip :skill="skill" size="sm" /></li>
                <li v-if="profile.skills.length > SKILLS" class="px-1.5 py-1 text-[13px] font-bold text-muted">{{ words.moreSkills(profile.skills.length - SKILLS) }}</li>
              </ul>
              <ul v-if="profile.experience.length" class="m-0 flex list-none flex-col gap-2.5 p-0">
                <li v-for="role in profile.experience.slice(0, 3)" :key="role.id" class="flex flex-col gap-0.5">
                  <b class="text-sm font-extrabold">{{ role.role }}</b>
                  <span class="text-[13px] font-medium text-muted">{{ role.company }}</span>
                </li>
              </ul>
              <AppButton kind="link" :to="{ name: 'crashr-profile-details' }" :label="words.changeInDetails" class="mt-auto self-start px-0" />
            </SectionCard>
            <HistoryList v-model:day="day" :rows="rows" class="min-[1000px]:col-span-2" />
          </div>
        </LoadState>
      </template>
    </LoadState>

    <FollowUpDialog
      v-model:open="follow.open"
      :subtitle="followEntry ? `${followEntry.job.title} · ${followEntry.job.company}` : ''"
      :saving="follow.saving"
      :error="follow.error"
      @save="followedUp"
    />
  </div>
</template>
