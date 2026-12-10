<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppButton from '@/features/common/components/AppButton.vue'
import EmptyState from '@/features/common/components/EmptyState.vue'
import FilterChips from '@/features/common/components/FilterChips.vue'
import ListCard from '@/features/common/components/ListCard.vue'
import LoadState from '@/features/common/components/LoadState.vue'
import PageHeader from '@/features/common/components/PageHeader.vue'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import SegmentedControl from '@/features/common/components/SegmentedControl.vue'
import { t } from '@/features/common/i18n'
import type { Channel, FollowUpInput } from '../api/applications.schema'
import { downloadIcs } from '../calendar'
import ApplicationRow from '../components/ApplicationRow.vue'
import ApplicationPanel from '../components/ApplicationPanel.vue'
import ContactedDialog from '../components/ContactedDialog.vue'
import FollowUpDialog from '../components/FollowUpDialog.vue'
import { eventOf } from '../components/events'
import UpNext from '../components/UpNext.vue'
import { useApplicationMutations } from '../composables/useApplications'
import { useTrackedJobs } from '../composables/useTrackedJobs'
import { COLUMNS, columnOf, followUpsAhead, upcoming, type Column } from '../stages'

const { tracked, loading, error } = useTrackedJobs()
const { setStatus, addFollowUp } = useApplicationMutations()

const now = ref(new Date())
const clock = setInterval(() => { now.value = new Date() }, 60_000)
onBeforeUnmount(() => clearInterval(clock))

const onBoard = computed(() => tracked.value.filter(entry => columnOf(entry.status) !== null))
const columns = computed(() => COLUMNS.map((id) => {
  const entries = onBoard.value.filter(entry => columnOf(entry.status) === id)
  return {
    id,
    label: t.value.applications.applicationsPage.columns[id],
    empty: t.value.applications.applicationsPage.columnEmpty[id],
    entries,
    total: entries.length,
  }
}))
const count = (id: Column) => columns.value.find(column => column.id === id)?.total ?? 0
const empty = computed(() => !onBoard.value.length)
const summary = computed(() => t.value.applications.applicationsPage.summary(onBoard.value.length - count('closed'), count('in_talks')))
const next = computed(() => upcoming(onBoard.value, now.value))
const followUps = computed(() => followUpsAhead(onBoard.value, now.value))

// Up next (follow-ups and interviews) and the board are two views; the address keeps the one picked.
type View = 'next' | 'board'
const route = useRoute()
const router = useRouter()
const view = computed<View>(() => {
  const asked = route.query.view
  if (asked === 'next' || asked === 'board') return asked
  return next.value.length || followUps.value.length ? 'next' : 'board'
})
const viewOptions = computed(() => [
  { value: 'next' as const, label: t.value.applications.applicationsPage.upNext, count: next.value.length + followUps.value.length, test: 'view-next' },
  { value: 'board' as const, label: t.value.applications.applicationsPage.board, count: onBoard.value.length, test: 'view-board' },
])
function pick(id: View) {
  router.replace({ query: { ...route.query, view: id } })
}

// The list shows the active stages, or one stage; the address keeps it too.
type Stage = 'active' | Column
const stage = computed<Stage>(() => {
  const asked = route.query.stage
  return typeof asked === 'string' && (asked === 'active' || (COLUMNS as readonly string[]).includes(asked)) ? asked as Stage : 'active'
})
const stageOptions = computed(() => [
  { value: 'active' as Stage, label: t.value.applications.applicationsPage.active, count: onBoard.value.length - count('closed'), test: 'filter-active' },
  ...columns.value.map(column => ({ value: column.id as Stage, label: column.label, count: column.total, test: `filter-${column.id}` })),
])
const listed = computed(() => (stage.value === 'active'
  ? columns.value.filter(column => column.id !== 'closed' && column.total)
  : columns.value.filter(column => column.id === stage.value)))
function filter(id: Stage) {
  router.replace({ query: { ...route.query, view: 'board', stage: id } })
}

function downloadAll() {
  const all = upcoming(onBoard.value, now.value, 366)
  downloadIcs(all.map(({ entry, interview }) => eventOf(entry, interview)), t.value.applications.applicationsPage.calendarFile)
}

const panel = reactive({ open: false, jobId: '', addInterview: false })
const panelEntry = computed(() => tracked.value.find(entry => entry.job.id === panel.jobId) ?? null)
function open(jobId: string, addInterview = false) {
  Object.assign(panel, { open: true, jobId, addInterview })
}

const contact = reactive({ open: false, jobId: '' })
function askContact(jobId: string) {
  Object.assign(contact, { open: true, jobId })
}
const contactEntry = computed(() => tracked.value.find(entry => entry.job.id === contact.jobId))
const follow = reactive({ open: false, jobId: '', saving: false, error: '' })
function askFollowUp(jobId: string) {
  Object.assign(follow, { open: true, jobId, error: '' })
}
const followEntry = computed(() => tracked.value.find(entry => entry.job.id === follow.jobId))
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

function contacted(details: { channel: Channel, contact_note?: string, at?: string }, planInterview: boolean) {
  const jobId = contact.jobId
  setStatus.mutate({ jobId, status: 'contacted', details })
  if (planInterview) open(jobId, true)
}
</script>

<template>
  <div class="flex w-full flex-col gap-6">
    <PageHeader :title="t.applications.applicationsPage.title" :subtitle="loading || error || empty ? t.applications.applicationsPage.subtitle : `${t.applications.applicationsPage.subtitle} ${summary}`">
      <template v-if="!loading && !error && !empty" #actions>
        <AppButton icon="i-lucide-chart-no-axes-column" :to="{ name: 'crashr-stats' }" :label="t.applications.applicationsPage.stats" />
        <AppButton v-if="next.length" icon="i-lucide-calendar" :label="t.applications.applicationsPage.calendar" @click="downloadAll" />
      </template>
    </PageHeader>

    <LoadState :loading="loading" :error="Boolean(error)" :error-title="t.applications.applicationsPage.loadError" :error-description="t.applications.tryLater">
      <EmptyState v-if="empty" :message="t.applications.applicationsPage.empty">
        <template #action>
          <AppButton :to="{ name: 'crashr-saved' }" :label="t.applications.applicationsPage.goToSaved" kind="primary" size="lg" block />
        </template>
      </EmptyState>
      <template v-else>
        <SegmentedControl :model-value="view" mode="tabs" :options="viewOptions" :label="t.applications.applicationsPage.view" @update:model-value="pick" />

        <template v-if="view === 'next'">
          <UpNext v-if="next.length || followUps.length" :items="next" :follow-ups="followUps" :now="now" @open="open" @follow-up="askFollowUp" />
          <EmptyState v-else :message="t.applications.applicationsPage.nothingNext" data-test="up-next-empty">
            <template #action>
              <AppButton :label="t.applications.applicationsPage.openBoard" class="self-start" @click="pick('board')" />
            </template>
          </EmptyState>
        </template>

        <template v-else>
          <FilterChips :model-value="stage" :options="stageOptions" :label="t.applications.applicationsPage.stage" @update:model-value="filter" />
          <EmptyState v-if="!listed.length" :message="t.applications.applicationsPage.noActive" />
          <section
            v-for="column in listed"
            :key="column.id"
            :aria-label="column.label"
            class="flex flex-col gap-2"
            :data-test="`stage-${column.id}`"
          >
            <SectionLabel :count="column.total" class="px-1">
              <span
                class="size-2 rounded-full"
                :class="{ cv_ready: 'bg-crashr-500', applied: 'bg-ink-400', in_talks: 'bg-crashr-300', closed: 'bg-ink-600' }[column.id]"
                aria-hidden="true"
              />
              {{ column.label }}
            </SectionLabel>
            <EmptyState v-if="!column.total" :message="column.empty" size="md" />
            <ListCard v-else :data-test="`cards-${column.id}`">
              <ApplicationRow v-for="entry in column.entries" :key="entry.job.id" :entry="entry" :now="now" @open="open" @contacted="askContact" @follow-up="askFollowUp" />
            </ListCard>
          </section>
        </template>
      </template>
    </LoadState>

    <ApplicationPanel v-model:open="panel.open" :entry="panelEntry" :add-interview="panel.addInterview" :now="now" @follow-up="askFollowUp" />
    <FollowUpDialog
      v-model:open="follow.open"
      :subtitle="followEntry ? `${followEntry.job.title} · ${followEntry.job.company}` : ''"
      :saving="follow.saving"
      :error="follow.error"
      @save="followedUp"
    />
    <ContactedDialog
      v-model:open="contact.open"
      :subtitle="contactEntry ? `${contactEntry.job.title} · ${contactEntry.job.company}` : ''"
      @save="contacted"
    />
  </div>
</template>
