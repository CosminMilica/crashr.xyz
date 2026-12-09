<script setup lang="ts">
import { computed, ref } from 'vue'
import { useApplicationMutations, useApplicationStatuses, useSkipsQuery } from '@/features/applications/composables/useApplications'
import ScoreTile from '@/features/common/components/ScoreTile.vue'
import { t } from '@/features/common/i18n'
import { formatTime } from '@/features/common/i18n/format'
import { cvApi } from '@/features/cv/api/cvApi'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import { matchingSkills } from '@/features/profile/skills'
import { UNREADABLE_REASONS, type Batch, type BatchLink, type JobCard, type UnreadableReason } from '../api/jobs.schema'
import { useJobsQuery } from '../composables/useJobs'
import { scoreJob } from '../fit'
import { hostOf, personOf } from '../match'
import { unreadableMessage } from '../reading'

const props = defineProps<{ batch: Batch, clearing?: boolean }>()
const emit = defineEmits<{ paste: [url: string], clear: [] }>()

const profile = useProfileQuery()
const { statuses } = useApplicationStatuses()
const skips = useSkipsQuery()
const { setStatus, skip } = useApplicationMutations()
const limitedUntil = ref<string | null>(null)

const ids = computed(() => props.batch.links.flatMap(link => (link.job_id ? [link.job_id] : [])))
const jobs = useJobsQuery(() => ({ ids: ids.value }), { enabled: () => ids.value.length > 0 })
const byId = computed(() => new Map((jobs.data.value?.items ?? []).map(job => [job.id, job])))

const total = computed(() => props.batch.links.length)
const read = computed(() => total.value - props.batch.counts.queued - props.batch.counts.reading)
const running = computed(() => props.batch.status === 'running')
const summary = computed(() => t.value.jobs.addJob.batch.summary(props.batch.counts.added, props.batch.counts.exists, props.batch.counts.failed))

interface Row { link: BatchLink, job?: JobCard, score?: ReturnType<typeof scoreJob>, state: 'saved' | 'skipped' | '' }

const rows = computed<Row[]>(() => props.batch.links.map((link) => {
  const job = link.job_id ? byId.value.get(link.job_id) : undefined
  const person = profile.data.value
  const score = job && person ? scoreJob(job, matchingSkills(person), personOf(person)) : undefined
  const tracked = job && statuses.value.has(job.id)
  const skipped = job && !tracked && (skips.data.value ?? []).includes(job.id)
  return { link, job, score, state: tracked ? 'saved' : skipped ? 'skipped' : '' }
}))

function reasonOf(link: BatchLink): UnreadableReason | 'unknown' {
  return UNREADABLE_REASONS.includes(link.reason as UnreadableReason) ? link.reason as UnreadableReason : 'unknown'
}

function save({ job, score }: Row) {
  if (!job) return
  setStatus.mutate({ jobId: job.id, status: 'saved', seen: score && { score: score.score, fit: score.fit } })
  // Claude reads a job's ad when the person saves it, as for an imported job; the service bounds how many a day.
  if (job.requirements_from !== 'rules') return
  cvApi.analyze(job.id).then((started) => {
    if (started.status === 'limited') limitedUntil.value = started.until
  }).catch(() => {})
}

function skipJob({ job, score }: Row) {
  if (job) skip.mutate({ jobId: job.id, seen: score && { score: score.score, fit: score.fit } })
}

const limitedNote = computed(() => {
  const until = limitedUntil.value ? new Date(limitedUntil.value) : null
  return until && !Number.isNaN(until.getTime()) ? t.value.jobs.addJob.batch.limited(formatTime(until)) : ''
})
</script>

<template>
  <section class="flex flex-col gap-3 rounded-[14px] border border-default bg-elevated p-[18px]" data-test="link-batch" :aria-busy="running">
    <div class="flex flex-col gap-1.5">
      <h2 class="m-0 text-[19px] font-extrabold tracking-tight">{{ running ? t.jobs.addJob.batch.reading : t.jobs.addJob.batch.done }}</h2>
      <p class="m-0 text-[13px] font-bold text-muted" role="status" data-test="batch-progress">
        {{ t.jobs.addJob.batch.progress(read, total) }}<template v-if="summary"> · {{ summary }}</template>
      </p>
      <svg viewBox="0 0 100 4" preserveAspectRatio="none" class="h-1.5 w-full" aria-hidden="true">
        <rect x="0" y="0" width="100" height="4" rx="2" class="fill-ink-700" />
        <rect x="0" y="0" :width="total ? (read / total) * 100 : 0" height="4" rx="2" class="fill-crashr-500" />
      </svg>
    </div>

    <ol class="m-0 flex list-none flex-col gap-2 p-0">
      <li
        v-for="row in rows"
        :key="row.link.position"
        class="flex items-center gap-3 rounded-xl border border-default p-3"
        data-test="batch-link"
        :data-status="row.link.status"
      >
        <ScoreTile v-if="row.score" :fit="row.score.fit" :rough="row.score.rough" size="sm" />
        <div class="flex min-w-0 flex-1 flex-col gap-0.5">
          <template v-if="row.job">
            <span class="truncate text-[15px] font-extrabold">{{ row.job.title }}</span>
            <span class="truncate text-[13px] font-medium text-muted">
              {{ [row.job.company, row.job.city].filter(Boolean).join(' · ') }}<template v-if="row.link.status === 'exists'"> · {{ t.jobs.addJob.batch.exists }}</template>
            </span>
          </template>
          <template v-else>
            <span class="truncate text-sm font-bold">{{ hostOf(row.link.url) || row.link.url }}</span>
            <span v-if="row.link.status === 'failed'" class="text-[13px] leading-snug font-medium text-ink-300">{{ unreadableMessage(reasonOf(row.link), row.link.url) }}</span>
            <span v-else-if="row.link.status === 'reading'" class="text-[13px] font-medium text-muted">{{ t.jobs.addJob.batch.inProgress }}</span>
            <span v-else-if="row.link.status === 'queued'" class="text-[13px] font-medium text-muted">{{ t.jobs.addJob.batch.queued }}</span>
          </template>
        </div>
        <div v-if="row.job" class="flex shrink-0 flex-wrap items-center justify-end gap-1.5">
          <span v-if="row.state" class="text-[13px] font-bold text-crashr-300" data-test="batch-state">{{ t.jobs.addJob.batch[row.state] }}</span>
          <template v-else>
            <UButton :label="t.jobs.addJob.batch.save" :aria-label="t.jobs.addJob.batch.saveJob(row.job.title)" size="sm" @click="save(row)" />
            <UButton :label="t.jobs.addJob.batch.skip" :aria-label="t.jobs.addJob.batch.skipJob(row.job.title)" size="sm" color="neutral" variant="outline" @click="skipJob(row)" />
          </template>
          <UButton :to="{ name: 'crashr-job', params: { id: row.job.id } }" :label="t.jobs.addJob.batch.open" :aria-label="t.jobs.addJob.batch.openJob(row.job.title)" size="sm" color="neutral" variant="ghost" />
        </div>
        <UButton v-else-if="row.link.status === 'failed'" :label="t.jobs.addJob.batch.pasteAd" size="sm" color="neutral" variant="outline" class="shrink-0" @click="emit('paste', row.link.url)" />
      </li>
    </ol>

    <p v-if="limitedNote" class="m-0 text-[13px] leading-snug font-medium text-muted" data-test="batch-limited">{{ limitedNote }}</p>
    <UButton :label="t.jobs.addJob.batch.clear" :loading="clearing" color="neutral" variant="link" size="sm" class="self-start px-1 text-[13px] text-muted underline" @click="emit('clear')" />
  </section>
</template>
