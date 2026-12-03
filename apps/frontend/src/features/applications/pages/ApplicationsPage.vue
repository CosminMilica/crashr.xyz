<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref } from 'vue'
import { t } from '@/features/common/i18n'
import type { Channel } from '../api/applications.schema'
import { downloadIcs } from '../calendar'
import ApplicationCard from '../components/ApplicationCard.vue'
import ApplicationPanel from '../components/ApplicationPanel.vue'
import ContactedDialog from '../components/ContactedDialog.vue'
import { eventOf } from '../components/events'
import UpNext from '../components/UpNext.vue'
import { useApplicationMutations } from '../composables/useApplications'
import { useTrackedJobs } from '../composables/useTrackedJobs'
import { COLUMNS, columnOf, upcoming, type Column } from '../stages'

/** How many cards a column shows before "Show more". */
const FIRST = 4

const { tracked, loading, error } = useTrackedJobs()
const { setStatus } = useApplicationMutations()

const now = ref(new Date())
const clock = setInterval(() => { now.value = new Date() }, 60_000)
onBeforeUnmount(() => clearInterval(clock))

// A phone shows one column at a time; a wide screen shows them side by side.
const shown = ref<Column>('cv_ready')
const showClosed = ref(false)
const expanded = reactive(new Set<Column>())

const onBoard = computed(() => tracked.value.filter(entry => columnOf(entry.status) !== null))
const columns = computed(() => COLUMNS.map((id) => {
  const entries = onBoard.value.filter(entry => columnOf(entry.status) === id)
  return {
    id,
    label: t.value.applications.applicationsPage.columns[id],
    empty: t.value.applications.applicationsPage.columnEmpty[id],
    entries: expanded.has(id) ? entries : entries.slice(0, FIRST),
    hidden: expanded.has(id) ? 0 : Math.max(0, entries.length - FIRST),
    total: entries.length,
  }
}))
const visible = computed(() => columns.value.filter(column => column.id !== 'closed' || showClosed.value))
const count = (id: Column) => columns.value.find(column => column.id === id)?.total ?? 0
const empty = computed(() => !onBoard.value.length)
const summary = computed(() => t.value.applications.applicationsPage.summary(onBoard.value.length - count('closed'), count('in_talks')))
const next = computed(() => upcoming(onBoard.value, now.value))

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
function contacted(details: { channel: Channel, contact_note?: string, at?: string }, planInterview: boolean) {
  const jobId = contact.jobId
  setStatus.mutate({ jobId, status: 'contacted', details })
  if (planInterview) open(jobId, true)
}
</script>

<template>
  <div class="mx-auto flex w-full max-w-[1280px] flex-col gap-6">
    <div class="flex flex-wrap items-end justify-between gap-4">
      <div class="flex flex-col gap-1">
        <h1 class="m-0 text-[28px] leading-tight font-extrabold tracking-tight">{{ t.applications.applicationsPage.title }}</h1>
        <p class="m-0 text-[15px] leading-snug font-medium text-muted">
          {{ loading || error || empty ? t.applications.applicationsPage.subtitle : `${t.applications.applicationsPage.subtitle} ${summary}` }}
        </p>
      </div>
      <div v-if="!loading && !error && !empty" class="flex flex-wrap gap-2">
        <UButton v-if="next.length" icon="i-lucide-calendar" :label="t.applications.applicationsPage.calendar" color="neutral" variant="outline" @click="downloadAll" />
        <UButton
          :label="showClosed ? t.applications.applicationsPage.hideClosed : t.applications.applicationsPage.showClosed(count('closed'))"
          :aria-pressed="showClosed"
          color="neutral"
          variant="outline"
          class="max-[899px]:hidden"
          @click="showClosed = !showClosed"
        />
      </div>
    </div>

    <USkeleton v-if="loading" class="h-40 w-full rounded-[14px]" />
    <UAlert v-else-if="error" color="error" variant="subtle" :title="t.applications.applicationsPage.loadError" :description="t.applications.tryLater" />
    <div v-else-if="empty" class="flex flex-col gap-2.5 rounded-[14px] border border-default bg-elevated p-[22px]">
      <p class="m-0 text-[15px] leading-normal font-medium text-muted">{{ t.applications.applicationsPage.empty }}</p>
      <UButton :to="{ name: 'crashr-saved' }" :label="t.applications.applicationsPage.goToSaved" size="lg" block class="justify-center" />
    </div>
    <template v-else>
      <UpNext v-if="next.length" :items="next" :now="now" @open="open" />

      <div role="group" :aria-label="t.applications.applicationsPage.stage" class="flex gap-1.5 overflow-x-auto min-[900px]:hidden">
        <UButton
          v-for="column in columns"
          :key="column.id"
          :label="`${column.label} ${column.total}`"
          :aria-pressed="shown === column.id"
          color="neutral"
          :variant="shown === column.id ? 'solid' : 'outline'"
          class="flex-none rounded-full"
          @click="shown = column.id"
        />
      </div>
      <div class="grid grid-cols-1 items-start gap-4" :class="showClosed ? 'min-[900px]:grid-cols-4' : 'min-[900px]:grid-cols-3'">
        <section
          v-for="column in columns"
          :key="column.id"
          :aria-label="column.label"
          class="flex-col gap-2.5 rounded-[16px] border p-3.5"
          :class="[
            shown === column.id ? 'flex' : 'hidden',
            visible.some(item => item.id === column.id) ? 'min-[900px]:flex' : 'min-[900px]:hidden',
            column.id === 'closed' ? 'border-dashed border-default' : 'border-default bg-muted',
          ]"
          :data-test="`stage-${column.id}`"
        >
          <div class="flex items-center gap-2.5 px-0.5 pb-1">
            <span
              class="size-2.5 rounded-full"
              :class="{ cv_ready: 'bg-crashr-500', applied: 'bg-ink-400', in_talks: 'bg-crashr-300', closed: 'bg-ink-600' }[column.id]"
              aria-hidden="true"
            />
            <h2 class="m-0 text-base font-extrabold">{{ column.label }}</h2>
            <span class="text-sm font-bold text-dimmed">{{ column.total }}</span>
          </div>
          <p v-if="!column.total" class="m-0 px-0.5 py-1 text-sm leading-snug font-medium text-muted">{{ column.empty }}</p>
          <ApplicationCard v-for="entry in column.entries" :key="entry.job.id" :entry="entry" :now="now" @open="open" @contacted="askContact" />
          <UButton
            v-if="column.hidden"
            :label="t.applications.applicationsPage.showMore(column.hidden)"
            color="neutral"
            variant="outline"
            class="justify-center border-dashed"
            @click="expanded.add(column.id)"
          />
        </section>
      </div>
    </template>

    <ApplicationPanel v-model:open="panel.open" :entry="panelEntry" :add-interview="panel.addInterview" :now="now" />
    <ContactedDialog
      v-model:open="contact.open"
      :subtitle="contactEntry ? `${contactEntry.job.title} · ${contactEntry.job.company}` : ''"
      @save="contacted"
    />
  </div>
</template>
