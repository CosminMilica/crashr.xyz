<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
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
const views = computed(() => [
  { id: 'next' as const, label: t.value.applications.applicationsPage.upNext, total: next.value.length + followUps.value.length },
  { id: 'board' as const, label: t.value.applications.applicationsPage.board, total: onBoard.value.length },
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
const stages = computed(() => [
  { id: 'active' as const, label: t.value.applications.applicationsPage.active, total: onBoard.value.length - count('closed') },
  ...columns.value.map(column => ({ id: column.id, label: column.label, total: column.total })),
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
    <div class="flex flex-wrap items-end justify-between gap-4">
      <div class="flex flex-col gap-1">
        <h1 class="m-0 text-[28px] leading-tight font-extrabold tracking-tight">{{ t.applications.applicationsPage.title }}</h1>
        <p class="m-0 text-[15px] leading-snug font-medium text-muted">
          {{ loading || error || empty ? t.applications.applicationsPage.subtitle : `${t.applications.applicationsPage.subtitle} ${summary}` }}
        </p>
      </div>
      <div v-if="!loading && !error && !empty" class="flex flex-wrap gap-2">
        <UButton icon="i-lucide-chart-no-axes-column" :to="{ name: 'crashr-stats' }" :label="t.applications.applicationsPage.stats" color="neutral" variant="outline" />
        <UButton v-if="next.length" icon="i-lucide-calendar" :label="t.applications.applicationsPage.calendar" color="neutral" variant="outline" @click="downloadAll" />
      </div>
    </div>

    <USkeleton v-if="loading" class="h-40 w-full rounded-[14px]" />
    <UAlert v-else-if="error" color="error" variant="subtle" :title="t.applications.applicationsPage.loadError" :description="t.applications.tryLater" />
    <div v-else-if="empty" class="flex flex-col gap-2.5 rounded-[14px] border border-default bg-elevated p-[22px]">
      <p class="m-0 text-[15px] leading-normal font-medium text-muted">{{ t.applications.applicationsPage.empty }}</p>
      <UButton :to="{ name: 'crashr-saved' }" :label="t.applications.applicationsPage.goToSaved" size="lg" block class="justify-center" />
    </div>
    <template v-else>
      <div role="tablist" :aria-label="t.applications.applicationsPage.view" class="flex gap-1 self-start rounded-[10px] bg-accented p-1">
        <button
          v-for="option in views"
          :key="option.id"
          type="button"
          role="tab"
          :aria-selected="view === option.id"
          class="flex min-h-9 items-center gap-1.5 rounded-lg px-3.5 text-sm font-extrabold"
          :class="view === option.id ? 'bg-ink-700 text-highlighted' : 'text-toned'"
          :data-test="`view-${option.id}`"
          @click="pick(option.id)"
        >
          {{ option.label }}<span class="font-bold text-dimmed">{{ option.total }}</span>
        </button>
      </div>

      <template v-if="view === 'next'">
        <UpNext v-if="next.length || followUps.length" :items="next" :follow-ups="followUps" :now="now" @open="open" @follow-up="askFollowUp" />
        <div v-else class="flex flex-col items-start gap-2.5 rounded-[14px] border border-default bg-elevated p-[22px]" data-test="up-next-empty">
          <p class="m-0 text-[15px] leading-normal font-medium text-muted">{{ t.applications.applicationsPage.nothingNext }}</p>
          <UButton :label="t.applications.applicationsPage.openBoard" color="neutral" variant="outline" @click="pick('board')" />
        </div>
      </template>

      <template v-else>
        <div role="group" :aria-label="t.applications.applicationsPage.stage" class="-mx-1 flex gap-1.5 overflow-x-auto px-1 pb-0.5">
          <UButton
            v-for="option in stages"
            :key="option.id"
            :aria-pressed="stage === option.id"
            color="neutral"
            :variant="stage === option.id ? 'solid' : 'outline'"
            class="flex-none rounded-full"
            :data-test="`filter-${option.id}`"
            @click="filter(option.id)"
          >
            {{ option.label }} <span class="opacity-60">{{ option.total }}</span>
          </UButton>
        </div>
        <p v-if="!listed.length" class="m-0 rounded-[14px] border border-default bg-elevated p-[22px] text-[15px] font-medium text-muted">
          {{ t.applications.applicationsPage.noActive }}
        </p>
        <section
          v-for="column in listed"
          :key="column.id"
          :aria-label="column.label"
          class="flex flex-col gap-2"
          :data-test="`stage-${column.id}`"
        >
          <h2 class="m-0 flex items-center gap-2 px-1 text-xs font-extrabold tracking-wider text-muted uppercase">
            <span
              class="size-2 rounded-full"
              :class="{ cv_ready: 'bg-crashr-500', applied: 'bg-ink-400', in_talks: 'bg-crashr-300', closed: 'bg-ink-600' }[column.id]"
              aria-hidden="true"
            />
            {{ column.label }}<span class="text-dimmed">{{ column.total }}</span>
          </h2>
          <p v-if="!column.total" class="m-0 rounded-[14px] border border-default bg-elevated p-4 text-sm font-medium text-muted">{{ column.empty }}</p>
          <ul v-else class="m-0 list-none divide-y divide-default overflow-hidden rounded-[14px] border border-default bg-elevated p-0" :data-test="`cards-${column.id}`">
            <ApplicationRow v-for="entry in column.entries" :key="entry.job.id" :entry="entry" :now="now" @open="open" @contacted="askContact" @follow-up="askFollowUp" />
          </ul>
        </section>
      </template>
    </template>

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
