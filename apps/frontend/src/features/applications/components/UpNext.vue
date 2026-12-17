<script setup lang="ts">
import { computed } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import ListCard from '@/features/common/components/ListCard.vue'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import { formatDate, formatTime, t } from '@/features/common/i18n'
import type { Interview } from '../api/applications.schema'
import { useApplicationMutations } from '../composables/useApplications'
import type { TrackedJob } from '../composables/useTrackedJobs'
import { downloadIcs } from '../calendar'
import { daysUntil, startOf, type Due } from '../stages'
import { eventOf } from './events'

/**
 * Follow-ups and interviews as one agenda: a `timeline` of day cards, or a `list` grouped late, today, tomorrow, this
 * week, later.
 */
const props = withDefaults(defineProps<{
  items: { entry: TrackedJob, interview: Interview }[]
  followUps?: { entry: TrackedJob, due: Due }[]
  now: Date
  from?: number
  limit?: number
  layout?: 'timeline' | 'list'
}>(), { followUps: () => [], from: 0, limit: undefined, layout: 'timeline' })
const emit = defineEmits<{ open: [jobId: string], followUp: [jobId: string] }>()
const { setStatus } = useApplicationMutations()

const rows = computed(() => [
  ...props.followUps.map(({ entry, due }) => {
    const days = daysUntil(due.at, props.now)
    return {
      key: `f-${entry.job.id}`,
      kind: 'follow-up' as const,
      entry,
      interview: null,
      noReply: due.noReply,
      at: due.at,
      days,
      soon: days < 0 ? t.value.applications.applicationsPage.late(-days) : t.value.applications.inDays(days),
      title: t.value.applications.applicationsPage.followUpTitle(entry.job.company),
      detail: entry.job.title,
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
      noReply: false,
      at,
      days: daysUntil(at, props.now),
      soon: t.value.applications.inDays(daysUntil(at, props.now)),
      title: `${t.value.applications.roundTitles[interview.round]} · ${entry.job.company}`,
      detail: `${entry.job.title} · ${t.value.applications.formats[interview.format]} · ${formatTime(at)} – ${formatTime(end)}`,
    }
  }),
].sort((a, b) => a.at.getTime() - b.at.getTime()).slice(props.from, props.limit === undefined ? undefined : props.from + props.limit))

type When = 'late' | 'today' | 'tomorrow' | 'week' | 'later'
const WHEN: When[] = ['late', 'today', 'tomorrow', 'week', 'later']
const whenOf = (days: number): When => (days < 0 ? 'late' : days === 0 ? 'today' : days === 1 ? 'tomorrow' : days < 7 ? 'week' : 'later')
const groups = computed(() => WHEN
  .map(when => ({ when, label: t.value.applications.applicationsPage.when[when], rows: rows.value.filter(row => whenOf(row.days) === when) }))
  .filter(group => group.rows.length))

// The agenda as a timeline: a card per day, the dot red for a late day, yellow for one with a follow-up.
const days = computed(() => {
  const list: { key: string, at: Date, days: number, rows: typeof rows.value }[] = []
  for (const row of rows.value) {
    const last = list.at(-1)
    if (last && last.days === row.days) last.rows.push(row)
    else list.push({ key: `d-${row.days}`, at: row.at, days: row.days, rows: [row] })
  }
  return list.map((day) => {
    const words = t.value.applications
    const weekday = formatDate(day.at, { weekday: 'long' })
    return {
      ...day,
      label: day.days === 0
        ? words.applicationsPage.when.today
        : day.days === 1 ? words.applicationsPage.when.tomorrow : `${weekday} · ${day.days < 0 ? words.applicationsPage.late(-day.days) : words.inDays(day.days)}`,
      dot: day.days < 0 ? 'border-error' : day.rows.some(row => row.kind === 'follow-up') ? 'border-warning' : 'border-crashr-300',
    }
  })
})
</script>

<template>
  <section class="@container" :aria-label="t.applications.applicationsPage.upNext" data-test="up-next">
    <div v-if="layout === 'list'" class="flex flex-col gap-5">
      <div v-for="group in groups" :key="group.when" class="flex flex-col gap-2" :data-test="`when-${group.when}`">
        <SectionLabel :count="group.rows.length" :tone="group.when === 'late' ? 'warning' : 'muted'" class="px-1">{{ group.label }}</SectionLabel>
        <ListCard>
          <li
            v-for="row in group.rows"
            :key="row.key"
            class="grid grid-cols-[3.25rem_minmax(0,1fr)_auto] items-center gap-x-4 @max-md:gap-x-3"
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
                <span class="flex-none text-xs font-bold max-[699px]:hidden @max-md:hidden" :class="row.days < 0 ? 'text-warning' : 'text-dimmed'">{{ row.soon }}</span>
              </div>
              <span class="truncate text-[13px] font-semibold text-muted">{{ row.detail }}</span>
            </div>
            <AppButton
              v-if="row.noReply"
              icon="i-lucide-circle-slash"
              :title="t.applications.applicationsPage.noReply"
              @click="setStatus.mutate({ jobId: row.entry.job.id, status: 'closed', details: { outcome: 'no_reply' } })"
            >
              <span class="@max-md:sr-only">{{ t.applications.applicationsPage.noReply }}</span>
            </AppButton>
            <AppButton v-else-if="row.kind === 'follow-up'" icon="i-lucide-send" :title="t.applications.applicationsPage.followedUp" @click="emit('followUp', row.entry.job.id)">
              <span class="@max-md:sr-only">{{ t.applications.applicationsPage.followedUp }}</span>
            </AppButton>
            <AppButton
              v-else
              icon="i-lucide-calendar-plus"
              :aria-label="t.applications.applicationsPage.addToCalendar"
              @click="downloadIcs([eventOf(row.entry, row.interview!)], `${row.interview!.id}.ics`)"
            />
          </li>
        </ListCard>
      </div>
    </div>
    <ol v-else class="m-0 flex list-none flex-col p-0">
      <li v-for="(day, index) in days" :key="day.key" class="grid grid-cols-[2.5rem_1.25rem_minmax(0,1fr)] gap-x-2.5 @max-md:gap-x-2" data-test="up-next-day">
        <div class="flex flex-col items-end pt-3 leading-none" aria-hidden="true">
          <b class="text-lg font-extrabold tabular-nums" :class="day.days < 0 ? 'text-warning' : ''">{{ day.at.getDate() }}</b>
          <span class="mt-1 text-xs font-bold text-dimmed">{{ formatDate(day.at, { month: 'short' }) }}</span>
        </div>
        <div class="relative flex justify-center" aria-hidden="true">
          <span class="absolute w-0.5 bg-accented" :class="[index === 0 ? 'top-4' : 'top-0', index === days.length - 1 ? 'h-4' : 'bottom-0']" />
          <span class="relative mt-4 size-3.5 rounded-full border-[3px] bg-default" :class="day.dot" />
        </div>
        <div class="min-w-0 pb-3">
          <section class="flex flex-col rounded-xl border border-default bg-elevated" :aria-label="day.label">
            <div class="flex justify-between gap-2 px-3.5 pt-3 pb-1 text-xs font-extrabold tracking-wider uppercase" :class="day.days < 0 ? 'text-warning' : 'text-dimmed'">
              <span class="truncate">{{ day.label }}</span>
              <span class="text-dimmed">{{ day.rows.length }}</span>
            </div>
            <ul class="m-0 flex list-none flex-col divide-y divide-default p-0">
              <li
                v-for="row in day.rows"
                :key="row.key"
                class="flex items-center gap-3 px-3.5 py-2.5"
                :data-test="row.kind === 'follow-up' ? 'up-next-follow-up' : 'up-next-interview'"
              >
                <UIcon :name="row.kind === 'follow-up' ? 'i-lucide-send' : 'i-lucide-calendar'" class="size-4 flex-none" :class="row.kind === 'follow-up' ? 'text-warning' : 'text-crashr-300'" />
                <div class="flex min-w-0 flex-1 flex-col gap-0.5">
                  <h3 class="m-0 min-w-0 truncate text-[15px] leading-snug font-extrabold">
                    <button type="button" class="cursor-pointer text-start hover:underline" @click="emit('open', row.entry.job.id)">{{ row.title }}</button>
                  </h3>
                  <span class="truncate text-[13px] font-semibold text-muted">{{ row.detail }}</span>
                </div>
                <AppButton
                  v-if="row.noReply"
                  icon="i-lucide-circle-slash"
                  :title="t.applications.applicationsPage.noReply"
                  @click="setStatus.mutate({ jobId: row.entry.job.id, status: 'closed', details: { outcome: 'no_reply' } })"
                >
                  <span class="@max-md:sr-only">{{ t.applications.applicationsPage.noReply }}</span>
                </AppButton>
                <AppButton v-else-if="row.kind === 'follow-up'" icon="i-lucide-send" :title="t.applications.applicationsPage.followedUp" @click="emit('followUp', row.entry.job.id)">
                  <span class="@max-md:sr-only">{{ t.applications.applicationsPage.followedUp }}</span>
                </AppButton>
                <AppButton
                  v-else
                  icon="i-lucide-calendar-plus"
                  :aria-label="t.applications.applicationsPage.addToCalendar"
                  @click="downloadIcs([eventOf(row.entry, row.interview!)], `${row.interview!.id}.ics`)"
                />
              </li>
            </ul>
          </section>
        </div>
      </li>
    </ol>
  </section>
</template>
