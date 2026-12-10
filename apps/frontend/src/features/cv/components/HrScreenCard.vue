<script setup lang="ts">
import { computed } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import SectionCard from '@/features/common/components/SectionCard.vue'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import { formatDate, languageTag, t } from '@/features/common/i18n'
import type { Job } from '@/features/jobs/api/jobs.schema'
import { knockoutFor, placeOf } from '@/features/jobs/match'
import type { Profile } from '@/features/profile/api/profile.schema'
import { languagesFor, monthDate, roleGaps } from '../interviewCard'

/** What an HR screen asks about, straight from the profile and the job: notice, salary, place, languages and gaps; the pitch goes in the slot. */
const props = defineProps<{ job: Job, profile: Profile }>()
const words = computed(() => t.value.cv.hr)
const month = (date: Date) => formatDate(date, { month: 'long', year: 'numeric' })

const notice = computed(() => {
  const start = monthDate(props.profile.available_from)
  return [
    props.profile.notice_period_weeks !== null ? words.value.noticeWeeks(props.profile.notice_period_weeks) : '',
    start ? words.value.availableFrom(month(start)) : '',
  ].filter(Boolean)
})

const salary = computed(() => {
  const { salary_min: min, salary_currency: currency, salary_period: period } = props.profile
  if (min === null) return ''
  const periods = t.value.profile.salaryPeriods as Record<string, string>
  return words.value.salaryRange([min.toLocaleString(languageTag()), currency, periods[period] ?? ''].filter(Boolean).join(' '))
})

const place = computed(() => {
  const { city, work_modes: modes, open_to_relocation: relocate } = props.profile
  const labels = t.value.jobs.workModes as Record<string, string>
  const mine = [city, modes.map(mode => labels[mode]?.toLowerCase() ?? mode).join(' / '), relocate ? words.value.relocation : ''].filter(Boolean).join(', ')
  return {
    job: words.value.jobPlace(placeOf(props.job)),
    mine: mine ? words.value.youPlace(mine) : words.value.placeUnknown,
    clash: mine ? knockoutFor(props.job, props.profile) : '',
  }
})

const languages = computed(() => languagesFor(props.job, props.profile).map(({ key, level }) => {
  const name = words.value.languageNames[key] ?? key
  return { key, line: level === null ? words.value.languageMissing(name) : words.value.languageListed(name, level), missing: level === null }
}))

const gaps = computed(() => roleGaps(props.profile.experience).map(gap =>
  words.value.gap(month(gap.from), month(gap.to), gap.months, gap.before.company || gap.before.role, gap.after.company || gap.after.role)))
</script>

<template>
  <SectionCard :title="words.title" icon="i-lucide-phone" data-test="hr-card">
    <p class="m-0 text-sm font-medium text-muted">{{ words.intro }}</p>
    <slot />

    <div class="flex flex-col gap-1" data-test="hr-notice">
      <SectionLabel as="h3">{{ words.notice }}</SectionLabel>
      <p v-for="line in notice" :key="line" class="m-0 text-sm font-medium">{{ line }}</p>
      <template v-if="!notice.length">
        <p class="m-0 text-sm font-medium text-warning">{{ words.noticeMissing }}</p>
        <AppButton :label="words.preferences" :to="{ name: 'crashr-preferences' }" kind="link" size="xs" class="self-start" />
      </template>
    </div>

    <div class="flex flex-col gap-1" data-test="hr-salary">
      <SectionLabel as="h3">{{ words.salary }}</SectionLabel>
      <p v-if="salary" class="m-0 text-sm font-medium">{{ salary }}</p>
      <template v-else>
        <p class="m-0 text-sm font-medium text-warning">{{ words.salaryMissing }}</p>
        <AppButton :label="words.preferences" :to="{ name: 'crashr-preferences' }" kind="link" size="xs" class="self-start" />
      </template>
    </div>

    <div class="flex flex-col gap-1" data-test="hr-place">
      <SectionLabel as="h3">{{ words.place }}</SectionLabel>
      <p class="m-0 text-sm font-medium">{{ place.job }}</p>
      <p class="m-0 text-sm font-medium">{{ place.mine }}</p>
      <p v-if="place.clash" class="m-0 text-sm font-semibold text-warning">{{ place.clash }}</p>
      <p v-else-if="place.mine !== words.placeUnknown" class="m-0 text-sm font-semibold text-success">{{ words.placeFits }}</p>
    </div>

    <div class="flex flex-col gap-1" data-test="hr-languages">
      <SectionLabel as="h3">{{ words.languages }}</SectionLabel>
      <p v-for="language in languages" :key="language.key" class="m-0 text-sm font-medium" :class="language.missing ? 'text-warning' : ''">{{ language.line }}</p>
      <p v-if="!languages.length" class="m-0 text-sm font-medium text-muted">{{ words.noLanguages }}</p>
    </div>

    <div class="flex flex-col gap-1" data-test="hr-gaps">
      <SectionLabel as="h3">{{ words.gaps }}</SectionLabel>
      <p v-for="gap in gaps" :key="gap" class="m-0 text-sm font-medium">{{ gap }}</p>
      <p v-if="!gaps.length" class="m-0 text-sm font-medium text-muted">{{ words.noGaps }}</p>
    </div>
  </SectionCard>
</template>
