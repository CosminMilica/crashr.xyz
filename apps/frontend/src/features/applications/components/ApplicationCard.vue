<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { formatDate, formatTime, t } from '@/features/common/i18n'
import { placeOf } from '@/features/jobs/match'
import { OUTCOMES, enteredAt, shortDate, statusLabel } from '../api/applications.schema'
import { useApplicationMutations } from '../composables/useApplications'
import type { TrackedJob } from '../composables/useTrackedJobs'
import { columnOf, daysUntil, followUpDue, nextInterview, startOf } from '../stages'

const props = defineProps<{ entry: TrackedJob, now: Date }>()
const emit = defineEmits<{ open: [jobId: string, addInterview?: boolean], contacted: [jobId: string], followUp: [jobId: string] }>()

const router = useRouter()
const { setStatus } = useApplicationMutations()
const jobId = computed(() => props.entry.job.id)
const application = computed(() => props.entry.application)
const column = computed(() => columnOf(application.value.status))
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
  <article
    class="flex flex-col gap-2.5 rounded-[12px] border bg-elevated p-3.5"
    :class="column === 'in_talks' ? 'border-crashr-500/50' : 'border-default'"
    :data-test="`card-${entry.job.id}`"
  >
    <div class="flex flex-col gap-0.5">
      <h3 class="m-0 text-[15px] leading-tight font-extrabold">
        <button type="button" class="cursor-pointer text-start hover:underline" @click="emit('open', entry.job.id)">{{ entry.job.title }}</button>
      </h3>
      <span class="text-[13px] font-semibold text-muted">{{ [entry.job.company, placeOf(entry.job)].filter(Boolean).join(' · ') }}</span>
    </div>

    <span v-if="column === 'cv_ready'" class="text-xs font-extrabold text-crashr-300" data-test="since">{{ entry.since }}</span>
    <template v-else-if="column === 'applied'">
      <span class="flex items-center gap-1.5 text-xs font-extrabold text-muted" data-test="since">
        <UIcon name="i-lucide-clock" class="size-4" />{{ appliedOn ? t.applications.applicationsPage.waiting(appliedOn) : entry.since }}
      </span>
    </template>
    <template v-else-if="column === 'in_talks'">
      <div class="flex flex-wrap gap-1.5">
        <UBadge :label="statusLabel(application.status)" :color="application.status === 'offer' ? 'success' : 'primary'" variant="soft" />
        <UBadge v-if="contactLine" :label="contactLine" color="neutral" variant="soft" />
      </div>
      <div v-if="nextLine" class="flex flex-col gap-0.5 rounded-[10px] bg-crashr-900 px-3 py-2.5" data-test="next-interview">
        <b class="flex items-center gap-1.5 text-sm font-extrabold text-white"><UIcon name="i-lucide-calendar" class="size-4" />{{ nextLine.when }}</b>
        <span class="text-xs font-bold text-crashr-200">{{ nextLine.what }}</span>
      </div>
      <span v-if="application.interviews.length" class="text-xs font-bold text-muted">{{ t.applications.applicationsPage.rounds(done, application.interviews.length) }}</span>
    </template>
    <div v-else class="flex flex-wrap items-center gap-1.5">
      <UBadge
        v-if="application.outcome"
        :label="t.applications.outcomes[application.outcome]"
        :color="application.outcome === 'accepted' ? 'success' : application.outcome === 'rejected' ? 'error' : 'neutral'"
        variant="soft"
      />
      <span class="text-xs font-bold text-muted" data-test="since">{{ entry.since }}</span>
    </div>
    <div v-if="due && (column === 'applied' || column === 'in_talks')" class="flex flex-col gap-2 rounded-[10px] bg-warning/10 p-2.5" data-test="follow-up">
      <span class="text-xs leading-snug font-bold text-warning">
        {{ due.noReply ? t.applications.applicationsPage.noReplyNow(due.sent) : t.applications.applicationsPage.followUpDue(due.late) }}
      </span>
      <div class="flex flex-wrap gap-1.5">
        <UButton :label="t.applications.applicationsPage.followedUp" icon="i-lucide-send" color="warning" variant="outline" size="xs" @click="emit('followUp', jobId)" />
        <UButton
          v-if="application.cv_ready_at"
          :to="{ name: 'crashr-cv', params: { id: jobId }, query: { letter: 'follow_up' } }"
          :label="t.applications.applicationsPage.openMessage"
          color="neutral"
          variant="ghost"
          size="xs"
        />
        <UButton :label="t.applications.applicationsPage.noReply" color="neutral" variant="ghost" size="xs" @click="close('no_reply')" />
      </div>
    </div>

    <div class="flex items-center gap-2">
      <template v-if="column === 'cv_ready'">
        <UButton icon="i-lucide-check" :label="t.applications.applicationsPage.applied" class="flex-1 justify-center" @click="setStatus.mutate({ jobId: entry.job.id, status: 'applied' })" />
        <UButton :label="t.applications.applicationsPage.viewCv" color="neutral" variant="outline" @click="router.push({ name: 'crashr-cv', params: { id: entry.job.id } })" />
      </template>
      <UButton
        v-else-if="column === 'applied'"
        icon="i-lucide-message-circle"
        :label="t.applications.applicationsPage.contacted"
        color="primary"
        variant="outline"
        class="flex-1 justify-center"
        @click="emit('contacted', entry.job.id)"
      />
      <template v-else-if="column === 'in_talks'">
        <UButton icon="i-lucide-plus" :label="t.applications.applicationsPage.interview" :aria-label="t.applications.applicationsPage.addInterview" color="neutral" variant="outline" class="flex-1 justify-center" @click="emit('open', entry.job.id, true)" />
        <UButton :label="t.applications.applicationsPage.open" color="neutral" variant="outline" class="flex-1 justify-center" @click="emit('open', entry.job.id)" />
      </template>
      <UButton v-else :label="t.applications.applicationsPage.open" color="neutral" variant="outline" class="flex-1 justify-center" @click="emit('open', entry.job.id)" />
      <UDropdownMenu :items="menu" :content="{ align: 'end' }">
        <UButton icon="i-lucide-ellipsis" :aria-label="t.applications.applicationsPage.more" color="neutral" variant="outline" />
      </UDropdownMenu>
    </div>
  </article>
</template>
