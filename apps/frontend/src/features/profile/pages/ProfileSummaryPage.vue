<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import AppButton from '@/features/common/components/AppButton.vue'
import EmptyState from '@/features/common/components/EmptyState.vue'
import LoadState from '@/features/common/components/LoadState.vue'
import SectionCard from '@/features/common/components/SectionCard.vue'
import SkillChip from '@/features/common/components/SkillChip.vue'
import StatTile from '@/features/common/components/StatTile.vue'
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
import { happenings } from '../activity'
import ActivityGrid from '../components/ActivityGrid.vue'
import HistoryList from '../components/HistoryList.vue'
import ReadinessCard from '../components/ReadinessCard.vue'

/** The skills shown before "+N more". */
const SKILLS = 12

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
const done = computed(() => happenings(tracked.value, now.value))
const moments = computed(() => done.value.map(item => item.moment))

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
            <AppButton kind="primary" icon="i-lucide-pencil" :to="{ name: 'crashr-profile-details' }" :label="words.editDetails" />
          </template>
        </ReadinessCard>

        <LoadState :loading="loading" :error="Boolean(error)" :error-title="t.applications.applicationsPage.loadError" :error-description="t.applications.tryLater">
          <dl class="m-0 grid grid-cols-2 gap-3 min-[900px]:grid-cols-4" data-test="summary-stats">
            <StatTile v-for="tile in tiles" :key="tile.key" :label="tile.label" :value="tile.value" :hint="tile.hint" />
          </dl>

          <div class="flex flex-col gap-4 min-[1000px]:grid min-[1000px]:grid-cols-[minmax(0,1fr)_22rem] min-[1000px]:items-start">
            <div class="flex min-w-0 flex-col gap-4">
              <ActivityGrid :moments="moments" :now="now" />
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
              <HistoryList :happenings="done" />
            </div>

            <aside class="flex min-w-0 flex-col gap-4">
              <h2 class="m-0 px-1 text-lg leading-tight font-extrabold">{{ words.upNext }}</h2>
              <UpNext v-if="next.length || followUps.length" :items="next" :follow-ups="followUps" :now="now" @open="id => router.push({ name: 'crashr-job', params: { id } })" @follow-up="askFollowUp" />
              <EmptyState v-else :message="words.nothingNext" size="md" data-test="summary-nothing-next" />

              <SectionCard :title="words.bring" size="lg" data-test="summary-bring">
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
                <AppButton kind="link" :to="{ name: 'crashr-profile-details' }" :label="words.changeInDetails" class="self-start px-0" />
              </SectionCard>
            </aside>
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
