<script setup lang="ts">
import { computed } from 'vue'
import { formatDate, formatTime, t } from '@/features/common/i18n'
import type { Interview } from '../api/applications.schema'
import type { TrackedJob } from '../composables/useTrackedJobs'
import { downloadIcs } from '../calendar'
import { daysUntil, startOf, type Due } from '../stages'
import { eventOf } from './events'

/** Follow-ups and interviews as one agenda, by day: late, today, tomorrow, this week, later. */
const props = defineProps<{ items: { entry: TrackedJob, interview: Interview }[], followUps?: { entry: TrackedJob, due: Due }[], now: Date }>()
const emit = defineEmits<{ open: [jobId: string], followUp: [jobId: string] }>()

type When = 'late' | 'today' | 'tomorrow' | 'week' | 'later'
const WHEN: When[] = ['late', 'today', 'tomorrow', 'week', 'later']
const whenOf = (days: number): When => (days < 0 ? 'late' : days === 0 ? 'today' : days === 1 ? 'tomorrow' : days < 7 ? 'week' : 'later')

const rows = computed(() => [
  ...(props.followUps ?? []).map(({ entry, due }) => {
    const days = daysUntil(due.at, props.now)
    return {
      key: `f-${entry.job.id}`,
      kind: 'follow-up' as const,
      entry,
      interview: null,
      at: due.at,
      days,
      title: t.value.applications.applicationsPage.followUpTitle(entry.job.company),
      detail: entry.job.title,
      soon: days < 0 ? t.value.applications.applicationsPage.late(-days) : t.value.applications.inDays(days),
    }
  }),
  ...props.items.map(({ entry, interview }) => {
    const at = startOf(interview)
    const end = new Date(at.getTime() + interview.minutes * 60_000)
    return {
      key: interview.id,
      kind: 'interview' as const,
      entry,
      interview,
      at,
      days: daysUntil(at, props.now),
      title: `${t.value.applications.roundTitles[interview.round]} · ${entry.job.company}`,
      detail: `${entry.job.title} · ${t.value.applications.formats[interview.format]} · ${formatTime(at)} – ${formatTime(end)}`,
      soon: t.value.applications.inDays(daysUntil(at, props.now)),
    }
  }),
].sort((a, b) => a.at.getTime() - b.at.getTime()))

const groups = computed(() => WHEN
  .map(when => ({ when, label: t.value.applications.applicationsPage.when[when], rows: rows.value.filter(row => whenOf(row.days) === when) }))
  .filter(group => group.rows.length))
</script>

<template>
  <section class="flex flex-col gap-5" :aria-label="t.applications.applicationsPage.upNext" data-test="up-next">
    <div v-for="group in groups" :key="group.when" class="flex flex-col gap-2" :data-test="`when-${group.when}`">
      <h2 class="m-0 flex items-center gap-2 px-1 text-xs font-extrabold tracking-wider uppercase" :class="group.when === 'late' ? 'text-warning' : 'text-muted'">
        {{ group.label }}<span class="text-dimmed">{{ group.rows.length }}</span>
      </h2>
      <ul class="m-0 list-none divide-y divide-default overflow-hidden rounded-[14px] border border-default bg-elevated p-0">
        <li
          v-for="row in group.rows"
          :key="row.key"
          class="grid grid-cols-[3.25rem_minmax(0,1fr)_auto] items-center gap-x-4 px-4 py-3"
          :data-test="row.kind === 'follow-up' ? 'up-next-follow-up' : 'up-next-interview'"
        >
          <div class="flex flex-col items-center leading-none" aria-hidden="true">
            <span class="text-[11px] font-extrabold tracking-wider uppercase" :class="row.kind === 'follow-up' ? 'text-warning' : 'text-crashr-300'">{{ formatDate(row.at, { weekday: 'short' }) }}</span>
            <b class="mt-1 text-xl font-extrabold text-highlighted">{{ row.at.getDate() }}</b>
            <span class="mt-0.5 text-[11px] font-bold text-dimmed uppercase">{{ formatDate(row.at, { month: 'short' }) }}</span>
          </div>
          <div class="flex min-w-0 flex-col gap-0.5">
            <div class="flex min-w-0 items-center gap-2">
              <UIcon :name="row.kind === 'follow-up' ? 'i-lucide-send' : 'i-lucide-calendar'" class="size-4 flex-none" :class="row.kind === 'follow-up' ? 'text-warning' : 'text-crashr-300'" />
              <h3 class="m-0 min-w-0 truncate text-[15px] leading-snug font-extrabold">
                <button type="button" class="cursor-pointer text-start hover:underline" @click="emit('open', row.entry.job.id)">{{ row.title }}</button>
              </h3>
              <span class="flex-none text-xs font-bold max-[699px]:hidden" :class="row.days < 0 ? 'text-warning' : 'text-dimmed'">{{ row.soon }}</span>
            </div>
            <span class="truncate text-[13px] font-semibold text-muted">{{ row.detail }}</span>
          </div>
          <UButton
            v-if="row.kind === 'follow-up'"
            icon="i-lucide-send"
            :label="t.applications.applicationsPage.followedUp"
            color="neutral"
            variant="outline"
            @click="emit('followUp', row.entry.job.id)"
          />
          <UButton
            v-else
            icon="i-lucide-calendar-plus"
            :aria-label="t.applications.applicationsPage.addToCalendar"
            color="neutral"
            variant="outline"
            @click="downloadIcs([eventOf(row.entry, row.interview!)], `${row.interview!.id}.ics`)"
          />
        </li>
      </ul>
    </div>
  </section>
</template>
