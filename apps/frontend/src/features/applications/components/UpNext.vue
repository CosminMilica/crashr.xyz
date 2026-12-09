<script setup lang="ts">
import { computed } from 'vue'
import { formatDate, formatTime, t } from '@/features/common/i18n'
import type { Interview } from '../api/applications.schema'
import type { TrackedJob } from '../composables/useTrackedJobs'
import { downloadIcs } from '../calendar'
import { daysUntil, startOf, type Due } from '../stages'
import { eventOf } from './events'

const props = defineProps<{ items: { entry: TrackedJob, interview: Interview }[], followUps?: { entry: TrackedJob, due: Due }[], now: Date }>()
const emit = defineEmits<{ open: [jobId: string], followUp: [jobId: string] }>()

const followCards = computed(() => (props.followUps ?? []).map(({ entry, due }) => {
  const days = daysUntil(due.at, props.now)
  return {
    entry,
    weekday: formatDate(due.at, { weekday: 'short' }),
    day: due.at.getDate(),
    month: formatDate(due.at, { month: 'short' }),
    title: t.value.applications.applicationsPage.followUpTitle(entry.job.company),
    soon: days < 0 ? t.value.applications.applicationsPage.late(-days) : t.value.applications.inDays(days),
    late: days < 0,
  }
}))

const cards = computed(() => props.items.map(({ entry, interview }) => {
  const at = startOf(interview)
  const end = new Date(at.getTime() + interview.minutes * 60_000)
  return {
    entry,
    interview,
    weekday: formatDate(at, { weekday: 'short' }),
    day: at.getDate(),
    month: formatDate(at, { month: 'short' }),
    title: `${t.value.applications.roundTitles[interview.round]} · ${entry.job.company}`,
    when: `${t.value.applications.formats[interview.format]} · ${formatTime(at)} – ${formatTime(end)}`,
    soon: t.value.applications.inDays(daysUntil(at, props.now)),
  }
}))
</script>

<template>
  <section class="flex flex-col gap-3" aria-labelledby="up-next" data-test="up-next">
    <h2 id="up-next" class="m-0 text-[13px] font-extrabold tracking-wider text-muted uppercase">{{ t.applications.applicationsPage.upNext }}</h2>
    <div class="grid grid-cols-1 gap-3.5 min-[700px]:grid-cols-2">
      <article v-for="card in followCards" :key="`f-${card.entry.job.id}`" class="flex items-center gap-4 rounded-[16px] border border-default bg-elevated p-4" data-test="up-next-follow-up">
        <div class="flex h-[76px] w-[68px] flex-none flex-col items-center justify-center rounded-[12px] bg-warning/15" aria-hidden="true">
          <span class="text-xs font-extrabold tracking-wider text-warning uppercase">{{ card.weekday }}</span>
          <b class="text-[28px] leading-none font-extrabold">{{ card.day }}</b>
          <span class="text-xs font-extrabold tracking-wider text-warning uppercase">{{ card.month }}</span>
        </div>
        <div class="flex min-w-0 flex-1 flex-col gap-1">
          <div class="flex flex-wrap items-center gap-2">
            <h3 class="m-0 text-[15px] leading-tight font-extrabold">
              <button type="button" class="cursor-pointer text-start hover:underline" @click="emit('open', card.entry.job.id)">{{ card.title }}</button>
            </h3>
            <UBadge :label="card.soon" :color="card.late ? 'warning' : 'neutral'" variant="soft" />
          </div>
          <span class="truncate text-[13px] font-semibold text-muted">{{ card.entry.job.title }}</span>
        </div>
        <UButton icon="i-lucide-send" :label="t.applications.applicationsPage.followedUp" color="neutral" variant="outline" @click="emit('followUp', card.entry.job.id)" />
      </article>
      <article v-for="card in cards" :key="card.interview.id" class="flex items-center gap-4 rounded-[16px] border border-default bg-elevated p-4">
        <div class="flex h-[76px] w-[68px] flex-none flex-col items-center justify-center rounded-[12px] bg-crashr-900" aria-hidden="true">
          <span class="text-xs font-extrabold tracking-wider text-crashr-200 uppercase">{{ card.weekday }}</span>
          <b class="text-[28px] leading-none font-extrabold text-white">{{ card.day }}</b>
          <span class="text-xs font-extrabold tracking-wider text-crashr-200 uppercase">{{ card.month }}</span>
        </div>
        <div class="flex min-w-0 flex-1 flex-col gap-1">
          <div class="flex flex-wrap items-center gap-2">
            <h3 class="m-0 text-[15px] leading-tight font-extrabold">
              <button type="button" class="cursor-pointer text-start hover:underline" @click="emit('open', card.entry.job.id)">{{ card.title }}</button>
            </h3>
            <UBadge :label="card.soon" color="neutral" variant="soft" />
          </div>
          <span class="truncate text-[13px] font-semibold text-muted">{{ card.entry.job.title }}</span>
          <span class="text-xs font-extrabold text-crashr-200">{{ card.when }}</span>
        </div>
        <UButton
          icon="i-lucide-calendar-plus"
          :aria-label="t.applications.applicationsPage.addToCalendar"
          color="neutral"
          variant="outline"
          @click="downloadIcs([eventOf(card.entry, card.interview)], `${card.interview.id}.ics`)"
        />
      </article>
    </div>
  </section>
</template>
