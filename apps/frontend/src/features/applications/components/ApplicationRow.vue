<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { formatDate, formatTime, t } from '@/features/common/i18n'
import { placeOf } from '@/features/jobs/match'
import { OUTCOMES, enteredAt, shortDate, statusLabel } from '../api/applications.schema'
import { useApplicationMutations } from '../composables/useApplications'
import type { TrackedJob } from '../composables/useTrackedJobs'
import { columnOf, daysUntil, followUpDue, nextInterview, startOf } from '../stages'

/** One application in the list: the job, where it stands, and the one thing to do next; the rest in its menu. */
const props = defineProps<{ entry: TrackedJob, now: Date }>()
const emit = defineEmits<{ open: [jobId: string, addInterview?: boolean], contacted: [jobId: string], followUp: [jobId: string] }>()

const router = useRouter()
const { setStatus } = useApplicationMutations()
const jobId = computed(() => props.entry.job.id)
const application = computed(() => props.entry.application)
const column = computed(() => columnOf(application.value.status))
const place = computed(() => [props.entry.job.company, placeOf(props.entry.job)].filter(Boolean).join(' · '))
const next = computed(() => nextInterview(application.value, props.now))
const done = computed(() => application.value.interviews.filter(interview => startOf(interview) <= props.now).length)
const appliedOn = computed(() => {
  const at = enteredAt(application.value, 'applied')
  return at ? shortDate(at) : ''
})
const contactLine = computed(() => {
  const at = enteredAt(application.value, 'contacted')
  if (!at) return ''
  const channel = application.value.contact_channel
  return channel ? t.value.applications.applicationsPage.contactedVia(shortDate(at), t.value.applications.channels[channel]) : t.value.applications.since.contacted(shortDate(at))
})
const due = computed(() => {
  if (column.value !== 'applied' && column.value !== 'in_talks') return null
  const next = followUpDue(application.value, props.now)
  const late = next ? -daysUntil(next.at, props.now) : -1
  return next && late >= 0 ? { ...next, late } : null
})
const nextLine = computed(() => {
  if (!next.value) return null
  const at = startOf(next.value)
  return {
    when: t.value.applications.applicationsPage.nextAt(formatDate(at, { weekday: 'short', day: 'numeric', month: 'short' }), formatTime(at)),
    what: `${t.value.applications.roundTitles[next.value.round]} · ${t.value.applications.formats[next.value.format]}`,
  }
})

const close = (outcome: (typeof OUTCOMES)[number]) => setStatus.mutate({ jobId: jobId.value, status: 'closed', details: { outcome } })
const menu = computed(() => [
  [
    { label: t.value.applications.applicationsPage.open, icon: 'i-lucide-panel-right-open', onSelect: () => emit('open', jobId.value) },
    { label: t.value.applications.applicationsPage.viewCv, icon: 'i-lucide-file-text', onSelect: () => router.push({ name: 'crashr-cv', params: { id: jobId.value } }) },
    { label: t.value.applications.details, icon: 'i-lucide-briefcase', onSelect: () => router.push({ name: 'crashr-job', params: { id: jobId.value } }) },
  ],
  // A follow-up due takes the row's button: what it replaced moves here.
  ...(due.value
    ? [[
        ...(column.value === 'applied'
          ? [{ label: t.value.applications.applicationsPage.contacted, icon: 'i-lucide-message-circle', onSelect: () => emit('contacted', jobId.value) }]
          : [{ label: t.value.applications.applicationsPage.addInterview, icon: 'i-lucide-calendar-plus', onSelect: () => emit('open', jobId.value, true) }]),
        ...(application.value.cv_ready_at
          ? [{ label: t.value.applications.applicationsPage.openMessage, icon: 'i-lucide-mail', to: { name: 'crashr-cv', params: { id: jobId.value }, query: { letter: 'follow_up' } } }]
          : []),
        { label: t.value.applications.applicationsPage.noReply, icon: 'i-lucide-circle-slash', onSelect: () => close('no_reply') },
      ]]
    : []),
  application.value.status === 'closed'
    ? [{ label: t.value.applications.panel.reopen, icon: 'i-lucide-rotate-ccw', onSelect: () => setStatus.mutate({ jobId: jobId.value, status: 'applied' }) }]
    : [
        ...(column.value === 'in_talks' && application.value.status !== 'offer'
          ? [{ label: t.value.applications.panel.gotOffer, icon: 'i-lucide-party-popper', onSelect: () => setStatus.mutate({ jobId: jobId.value, status: 'offer' }) }]
          : []),
        {
          label: t.value.applications.panel.closeApplication,
          icon: 'i-lucide-archive',
          children: OUTCOMES.map(outcome => ({ label: t.value.applications.outcomes[outcome], onSelect: () => close(outcome) })),
        },
      ],
])
</script>

<template>
  <li
    class="grid grid-cols-1 items-center gap-x-5 gap-y-2.5 px-4 py-3.5 min-[700px]:grid-cols-[minmax(0,1fr)_minmax(0,17rem)_auto]"
    :data-test="`card-${entry.job.id}`"
  >
    <div class="flex min-w-0 flex-col gap-0.5">
      <h3 class="m-0 truncate text-[15px] leading-snug font-extrabold">
        <button type="button" class="cursor-pointer text-start hover:underline" :title="entry.job.title" @click="emit('open', entry.job.id)">{{ entry.job.title }}</button>
      </h3>
      <span class="truncate text-[13px] font-semibold text-muted">{{ place }}</span>
    </div>

    <div class="flex min-w-0 flex-col items-start gap-1 text-xs font-bold">
      <span v-if="due" class="flex items-center gap-1.5 text-warning" data-test="follow-up">
        <UIcon name="i-lucide-bell-ring" class="size-4 flex-none" />
        <span class="truncate">{{ due.noReply ? t.applications.applicationsPage.noReplyNow(due.sent) : t.applications.applicationsPage.followUpDue(due.late) }}</span>
      </span>
      <span v-if="column === 'cv_ready'" class="text-crashr-300" data-test="since">{{ entry.since }}</span>
      <span v-else-if="column === 'applied'" class="flex items-center gap-1.5 text-muted" data-test="since">
        <UIcon name="i-lucide-clock" class="size-4 flex-none" /><span class="truncate">{{ appliedOn ? t.applications.applicationsPage.waiting(appliedOn) : entry.since }}</span>
      </span>
      <template v-else-if="column === 'in_talks'">
        <span v-if="nextLine" class="flex items-center gap-1.5 text-crashr-200" data-test="next-interview">
          <UIcon name="i-lucide-calendar" class="size-4 flex-none" /><span class="truncate">{{ nextLine.when }} · {{ nextLine.what }}</span>
        </span>
        <span class="flex flex-wrap items-center gap-1.5 text-muted">
          <UBadge :label="statusLabel(application.status)" :color="application.status === 'offer' ? 'success' : 'primary'" variant="soft" size="sm" />
          <span v-if="application.interviews.length">{{ t.applications.applicationsPage.rounds(done, application.interviews.length) }}</span>
          <span v-else-if="contactLine" class="truncate">{{ contactLine }}</span>
        </span>
      </template>
      <span v-else class="flex flex-wrap items-center gap-1.5 text-muted">
        <UBadge
          v-if="application.outcome"
          :label="t.applications.outcomes[application.outcome]"
          :color="application.outcome === 'accepted' ? 'success' : application.outcome === 'rejected' ? 'error' : 'neutral'"
          variant="soft"
          size="sm"
        />
        <span data-test="since">{{ entry.since }}</span>
      </span>
    </div>

    <div class="flex items-center justify-end gap-2">
      <UButton v-if="due" icon="i-lucide-send" :label="t.applications.applicationsPage.followedUp" color="warning" variant="outline" @click="emit('followUp', jobId)" />
      <template v-else-if="column === 'cv_ready'">
        <UButton :label="t.applications.applicationsPage.viewCv" color="neutral" variant="ghost" @click="router.push({ name: 'crashr-cv', params: { id: entry.job.id } })" />
        <UButton icon="i-lucide-check" :label="t.applications.applicationsPage.applied" @click="setStatus.mutate({ jobId: entry.job.id, status: 'applied' })" />
      </template>
      <UButton
        v-else-if="column === 'applied'"
        icon="i-lucide-message-circle"
        :label="t.applications.applicationsPage.contacted"
        color="primary"
        variant="outline"
        @click="emit('contacted', entry.job.id)"
      />
      <UButton
        v-else-if="column === 'in_talks'"
        icon="i-lucide-plus"
        :label="t.applications.applicationsPage.interview"
        :aria-label="t.applications.applicationsPage.addInterview"
        color="neutral"
        variant="outline"
        @click="emit('open', entry.job.id, true)"
      />
      <UButton v-else :label="t.applications.applicationsPage.open" color="neutral" variant="outline" @click="emit('open', entry.job.id)" />
      <UDropdownMenu :items="menu" :content="{ align: 'end' }">
        <UButton icon="i-lucide-ellipsis" :aria-label="t.applications.applicationsPage.more" color="neutral" variant="ghost" />
      </UDropdownMenu>
    </div>
  </li>
</template>
