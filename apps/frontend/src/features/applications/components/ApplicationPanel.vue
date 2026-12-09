<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { formatDate, formatTime, t } from '@/features/common/i18n'
import { placeOf } from '@/features/jobs/match'
import ConfirmDialog from '@/shared/components/ConfirmDialog.vue'
import { OUTCOMES, atLeast, shortDate, statusLabel, type ApplicationStatus, type Interview, type InterviewInput } from '../api/applications.schema'
import { useApplicationMutations } from '../composables/useApplications'
import type { TrackedJob } from '../composables/useTrackedJobs'
import { downloadIcs } from '../calendar'
import { FOLLOW_UP_DAYS, daysUntil, followUpDue, history, startOf } from '../stages'
import { eventOf } from './events'
import InterviewForm from './InterviewForm.vue'

const props = defineProps<{ open: boolean, entry: TrackedJob | null, addInterview?: boolean, now: Date }>()
const emit = defineEmits<{ 'update:open': [value: boolean], followUp: [jobId: string] }>()

const { setStatus, saveNote, addInterview: add, updateInterview, removeInterview, removeFollowUp, remind, remove } = useApplicationMutations()
const application = computed(() => props.entry?.application ?? null)
const jobId = computed(() => props.entry?.job.id ?? '')

/** The form shown: 'new', an interview's id, or none. */
const editing = ref<string | null>(null)
const formError = ref('')
const saving = ref(false)
watch(() => [props.open, jobId.value] as const, ([open]) => {
  if (open) editing.value = props.addInterview ? 'new' : null
  formError.value = ''
}, { immediate: true })

const STAGES: ApplicationStatus[] = ['cv_ready', 'applied', 'contacted', 'interview', 'offer']
const stageItems = computed(() => STAGES.map(value => ({ value, label: statusLabel(value) })))
function changeStage(status: ApplicationStatus) {
  if (application.value && status !== application.value.status) setStatus.mutate({ jobId: jobId.value, status })
}
const closeItems = computed(() => [OUTCOMES.map(outcome => ({
  label: t.value.applications.outcomes[outcome],
  onSelect: () => setStatus.mutate({ jobId: jobId.value, status: 'closed', details: { outcome } }),
}))])

const interviews = computed(() => (application.value?.interviews ?? []).map((interview) => {
  const at = startOf(interview)
  const end = new Date(at.getTime() + interview.minutes * 60_000)
  const link = interview.place && /^https?:\/\//i.test(interview.place) ? interview.place : null
  return {
    interview,
    weekday: formatDate(at, { weekday: 'short' }),
    day: at.getDate(),
    month: formatDate(at, { month: 'short' }),
    title: t.value.applications.roundTitles[interview.round],
    when: `${t.value.applications.formats[interview.format]} · ${formatTime(at)} – ${formatTime(end)}`,
    soon: end > props.now ? t.value.applications.inDays(daysUntil(at, props.now)) : '',
    link,
    place: link ? null : interview.place,
  }
}))
const interviewMenu = (interview: Interview) => [[
  { label: t.value.applications.panel.edit, icon: 'i-lucide-pencil', onSelect: () => { editing.value = interview.id } },
  { label: t.value.applications.panel.addToCalendar, icon: 'i-lucide-calendar-plus', onSelect: () => props.entry && downloadIcs([eventOf(props.entry, interview)], `${interview.id}.ics`) },
  { label: t.value.applications.panel.remove, icon: 'i-lucide-trash-2', color: 'error' as const, onSelect: () => removeInterview.mutate({ jobId: jobId.value, id: interview.id }) },
]]

async function saveInterview(input: InterviewInput) {
  saving.value = true
  formError.value = ''
  try {
    if (editing.value === 'new') await add.mutateAsync({ jobId: jobId.value, input })
    else if (editing.value) await updateInterview.mutateAsync({ jobId: jobId.value, id: editing.value, input })
    editing.value = null
  }
  catch {
    formError.value = t.value.applications.interviewForm.saveError
  }
  finally {
    saving.value = false
  }
}

const canFollowUp = computed(() => ['applied', 'contacted', 'interview', 'offer'].includes(application.value?.status ?? ''))
const followUps = computed(() => (application.value?.follow_ups ?? []).map(followUp => ({
  followUp,
  title: `${t.value.applications.channels[followUp.channel]} · ${shortDate(new Date(followUp.sent_at))}`,
})))
const nextFollowUp = computed(() => {
  const due = application.value ? followUpDue(application.value, props.now) : null
  if (!due) return t.value.applications.panel.noReminder
  return due.noReply ? t.value.applications.panel.noReplyFrom(shortDate(due.at)) : t.value.applications.panel.nextFollowUp(shortDate(due.at))
})
const pad = (n: number) => String(n).padStart(2, '0')
const today = computed(() => `${props.now.getFullYear()}-${pad(props.now.getMonth() + 1)}-${pad(props.now.getDate())}`)
const remindError = ref(false)
watch(jobId, () => { remindError.value = false })
function remindOn(day: string | null) {
  remindError.value = false
  remind.mutate({ jobId: jobId.value, on: day || null }, { onError: () => { remindError.value = true } })
}

const moments = computed(() => (application.value ? history(application.value) : []).map((moment) => {
  if (moment.kind === 'interview') {
    return {
      key: `i-${moment.interview.id}`,
      title: `${t.value.applications.panel.historyInterview(t.value.applications.roundTitles[moment.interview.round], t.value.applications.formats[moment.interview.format])} · ${shortDate(moment.at)}`,
      detail: '',
      done: moment.at <= props.now,
    }
  }
  if (moment.kind === 'follow_up') {
    return {
      key: `f-${moment.followUp.id}`,
      title: `${t.value.applications.panel.historyFollowUp(t.value.applications.channels[moment.followUp.channel])} · ${shortDate(moment.at)}`,
      detail: moment.followUp.note ?? '',
      done: true,
    }
  }
  const app = application.value!
  const channel = moment.status === 'contacted' && app.contact_channel ? t.value.applications.channels[app.contact_channel] : ''
  const detail = moment.status === 'contacted' && (channel || app.contact_note)
    ? t.value.applications.panel.contactNote(channel, app.contact_note ?? '')
    : moment.status === 'closed' && app.outcome ? t.value.applications.outcomes[app.outcome] : ''
  return { key: `s-${moment.status}`, title: t.value.applications.since[moment.status](shortDate(moment.at)), detail, done: true }
}))

// Notes save a moment after the person stops typing, and when the panel closes.
const note = ref('')
const noteState = ref<'' | 'saved' | 'error'>('')
let timer: ReturnType<typeof setTimeout> | undefined
let pending: { jobId: string, note: string } | null = null
watch(() => [props.open, jobId.value] as const, () => {
  note.value = application.value?.note ?? ''
  noteState.value = ''
}, { immediate: true })
function flush() {
  clearTimeout(timer)
  if (!pending) return
  const change = pending
  pending = null
  saveNote.mutate(change, {
    onSuccess: () => { noteState.value = 'saved' },
    onError: () => { noteState.value = 'error' },
  })
}
function typed(value: string) {
  note.value = value
  noteState.value = ''
  pending = { jobId: jobId.value, note: value }
  clearTimeout(timer)
  timer = setTimeout(flush, 800)
}
watch(() => props.open, (open) => {
  if (!open) flush()
})
onBeforeUnmount(flush)

const confirmRemove = ref(false)
function removeApplication() {
  remove.mutate(jobId.value)
  emit('update:open', false)
}
</script>

<template>
  <USlideover
    :open="open"
    :title="entry?.job.title ?? ''"
    :description="entry ? [entry.job.company, placeOf(entry.job)].filter(Boolean).join(' · ') : ''"
    :close="false"
    :ui="{ content: 'max-w-[620px]', title: 'text-xl font-extrabold', body: 'flex flex-col gap-6' }"
    @update:open="emit('update:open', $event)"
  >
    <template #actions>
      <UButton icon="i-lucide-x" :aria-label="t.applications.panel.close" color="neutral" variant="ghost" class="ms-auto" @click="emit('update:open', false)" />
    </template>
    <template #body>
      <div v-if="entry && application" class="flex flex-col gap-6" data-test="application-panel">
        <div class="flex flex-wrap items-center gap-2">
          <UBadge v-if="application.status === 'closed'" :label="application.outcome ? t.applications.outcomes[application.outcome] : statusLabel('closed')" color="neutral" variant="soft" size="lg" />
          <USelect
            v-else
            :model-value="application.status"
            :items="stageItems"
            :aria-label="t.applications.panel.stage"
            class="min-w-40"
            data-test="stage-select"
            @update:model-value="(value: unknown) => changeStage(value as ApplicationStatus)"
          />
          <UButton :to="{ name: 'crashr-cv', params: { id: entry.job.id } }" :label="t.applications.panel.viewCv" color="neutral" variant="outline" size="sm" />
          <UButton :to="{ name: 'crashr-job', params: { id: entry.job.id } }" :label="t.applications.panel.jobAd" color="neutral" variant="outline" size="sm" />
          <UButton
            v-if="atLeast(application.status, 'applied') && application.status !== 'closed'"
            :to="{ name: 'crashr-interview', params: { id: entry.job.id } }"
            :label="t.applications.panel.prepareInterview"
            icon="i-lucide-messages-square"
            size="sm"
            data-test="prepare-interview"
          />
        </div>

        <section class="flex flex-col gap-3" aria-labelledby="panel-interviews">
          <h3 id="panel-interviews" class="m-0 text-[13px] font-extrabold tracking-wider text-muted uppercase">{{ t.applications.panel.interviews }}</h3>
          <p v-if="!interviews.length && editing !== 'new'" class="m-0 text-sm font-medium text-muted">{{ t.applications.panel.noInterviews }}</p>
          <template v-for="item in interviews" :key="item.interview.id">
            <InterviewForm v-if="editing === item.interview.id" :interview="item.interview" :saving="saving" :error="formError" @save="saveInterview" @cancel="editing = null" />
            <article v-else class="flex gap-3.5 rounded-[14px] border border-default bg-elevated p-3.5" data-test="interview">
              <div class="flex h-[66px] w-[58px] flex-none flex-col items-center justify-center rounded-[10px] bg-crashr-900" aria-hidden="true">
                <span class="text-[11px] font-extrabold tracking-wider text-crashr-200 uppercase">{{ item.weekday }}</span>
                <b class="text-2xl leading-none font-extrabold text-white">{{ item.day }}</b>
                <span class="text-[11px] font-extrabold tracking-wider text-crashr-200 uppercase">{{ item.month }}</span>
              </div>
              <div class="flex min-w-0 flex-1 flex-col gap-1">
                <div class="flex flex-wrap items-center gap-2">
                  <b class="text-base">{{ item.title }}</b>
                  <UBadge v-if="item.soon" :label="item.soon" color="neutral" variant="soft" />
                </div>
                <span class="text-[13px] font-bold text-toned">
                  {{ item.when }}<template v-if="item.link"> · <a :href="item.link" target="_blank" rel="noopener noreferrer" class="text-crashr-300 underline">{{ t.applications.panel.openLink }}</a></template>
                </span>
                <span v-if="item.place" class="text-[13px] font-semibold text-muted">{{ item.place }}</span>
                <span v-if="item.interview.with_whom" class="text-[13px] font-semibold text-muted">{{ t.applications.panel.with(item.interview.with_whom) }}</span>
                <p v-if="item.interview.notes" class="m-0 text-[13px] leading-snug font-medium whitespace-pre-line text-muted">{{ item.interview.notes }}</p>
              </div>
              <UDropdownMenu :items="interviewMenu(item.interview)" :content="{ align: 'end' }">
                <UButton icon="i-lucide-ellipsis" :aria-label="t.applications.panel.interviewActions" color="neutral" variant="ghost" />
              </UDropdownMenu>
            </article>
          </template>
          <InterviewForm v-if="editing === 'new'" :saving="saving" :error="formError" @save="saveInterview" @cancel="editing = null" />
          <UButton v-else-if="application.status !== 'closed'" icon="i-lucide-plus" :label="t.applications.panel.addInterview" color="neutral" variant="outline" class="self-start" @click="editing = 'new'" />
        </section>

        <section v-if="canFollowUp || followUps.length" class="flex flex-col gap-3" aria-labelledby="panel-follow-ups" data-test="follow-ups">
          <h3 id="panel-follow-ups" class="m-0 text-[13px] font-extrabold tracking-wider text-muted uppercase">{{ t.applications.panel.followUps }}</h3>
          <p v-if="!followUps.length" class="m-0 text-sm font-medium text-muted">{{ t.applications.panel.noFollowUps }}</p>
          <ul v-else class="m-0 flex list-none flex-col gap-2 p-0">
            <li v-for="item in followUps" :key="item.followUp.id" class="flex items-start gap-3 rounded-[12px] border border-default bg-elevated p-3" data-test="follow-up-sent">
              <div class="flex min-w-0 flex-1 flex-col gap-0.5">
                <b class="text-sm">{{ item.title }}</b>
                <span v-if="item.followUp.note" class="text-[13px] font-semibold whitespace-pre-line text-muted">{{ item.followUp.note }}</span>
              </div>
              <UButton icon="i-lucide-trash-2" :aria-label="t.applications.panel.removeFollowUp" color="neutral" variant="ghost" size="sm" @click="removeFollowUp.mutate({ jobId, id: item.followUp.id })" />
            </li>
          </ul>
          <template v-if="canFollowUp">
            <p class="m-0 text-sm font-semibold text-toned" data-test="next-follow-up">{{ nextFollowUp }}</p>
            <div class="flex flex-wrap items-end gap-2.5">
              <UFormField :label="t.applications.panel.remindOn">
                <UInput
                  type="date"
                  :model-value="application.remind_on ?? ''"
                  :min="today"
                  data-test="remind-on"
                  @update:model-value="(value: unknown) => remindOn(String(value ?? ''))"
                />
              </UFormField>
              <UButton v-if="application.remind_on" :label="t.applications.panel.cadence(FOLLOW_UP_DAYS)" color="neutral" variant="ghost" size="sm" @click="remindOn(null)" />
              <UButton icon="i-lucide-send" :label="t.applications.panel.followedUp" color="neutral" variant="outline" class="ms-auto" @click="emit('followUp', jobId)" />
            </div>
            <p v-if="remindError" role="alert" class="m-0 text-xs font-semibold text-error">{{ t.applications.panel.remindError }}</p>
          </template>
        </section>

        <section class="flex flex-col gap-3" aria-labelledby="panel-history">
          <h3 id="panel-history" class="m-0 text-[13px] font-extrabold tracking-wider text-muted uppercase">{{ t.applications.panel.history }}</h3>
          <ol class="m-0 flex list-none flex-col gap-3.5 p-0" data-test="history">
            <li v-for="moment in moments" :key="moment.key" class="flex items-start gap-3">
              <span class="mt-1 size-3 flex-none rounded-full" :class="moment.done ? 'bg-crashr-400' : 'border-2 border-accented'" aria-hidden="true" />
              <div class="flex flex-col gap-0.5">
                <b class="text-sm">{{ moment.title }}</b>
                <span v-if="moment.detail" class="text-[13px] font-semibold text-muted">{{ moment.detail }}</span>
              </div>
            </li>
          </ol>
        </section>

        <section class="flex flex-col gap-2" aria-labelledby="panel-notes">
          <h3 id="panel-notes" class="m-0 text-[13px] font-extrabold tracking-wider text-muted uppercase">{{ t.applications.panel.notes }}</h3>
          <UTextarea
            :model-value="note"
            :aria-label="t.applications.panel.notesLabel"
            :placeholder="t.applications.panel.notesPlaceholder"
            :rows="4"
            maxlength="4000"
            class="w-full"
            data-test="notes"
            @update:model-value="(value: string) => typed(String(value))"
            @blur="flush"
          />
          <span class="text-xs font-semibold" :class="noteState === 'error' ? 'text-error' : 'text-muted'" aria-live="polite">
            {{ noteState === 'error' ? t.applications.panel.notesError : noteState === 'saved' ? t.applications.panel.notesSaved : t.applications.panel.notesHint }}
          </span>
        </section>
      </div>
    </template>
    <template #footer>
      <div v-if="application" class="flex w-full flex-wrap gap-2.5">
        <template v-if="application.status === 'closed'">
          <UButton icon="i-lucide-rotate-ccw" :label="t.applications.panel.reopen" color="neutral" variant="outline" @click="setStatus.mutate({ jobId, status: 'applied' })" />
        </template>
        <template v-else>
          <UButton v-if="application.status !== 'offer'" icon="i-lucide-party-popper" :label="t.applications.panel.gotOffer" color="success" variant="outline" @click="setStatus.mutate({ jobId, status: 'offer' })" />
          <UDropdownMenu :items="closeItems" :content="{ align: 'start' }">
            <UButton :label="t.applications.panel.closeApplication" trailing-icon="i-lucide-chevron-down" color="neutral" variant="outline" />
          </UDropdownMenu>
        </template>
        <UButton :label="t.applications.panel.removeApplication" color="error" variant="ghost" class="ms-auto" @click="confirmRemove = true" />
      </div>
      <ConfirmDialog
        v-model:open="confirmRemove"
        :title="t.applications.panel.removeTitle"
        :description="t.applications.panel.removeDescription"
        :confirm-label="t.applications.panel.removeApplication"
        :cancel-label="t.applications.interviewForm.cancel"
        @confirm="removeApplication"
      />
    </template>
  </USlideover>
</template>
