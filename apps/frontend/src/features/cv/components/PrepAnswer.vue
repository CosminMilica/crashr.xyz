<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import AppBadge from '@/features/common/components/AppBadge.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import { t } from '@/features/common/i18n'
import type { Profile } from '@/features/profile/api/profile.schema'
import type { InterviewPrep, InterviewQuestion } from '../api/cv.schema'
import ClaimSentences from './ClaimSentences.vue'
import MissingFactCard from './MissingFactCard.vue'

/**
 * A likely question: where it comes from, why they may ask it, an answer the person can refuse sentence by
 * sentence, and the story it uses with how well it fits; with no story, what is missing and a box to tell it.
 */
defineProps<{
  question: InterviewQuestion
  /** The title of the story it uses, empty when it uses none the person still has. */
  story: string
  storyAt?: RouteLocationRaw
  missing?: InterviewPrep['missing'][number]
  profile?: Profile
  busy?: boolean
}>()
defineEmits<{ refuse: [sentence: string] }>()
</script>

<template>
  <AppCard as="li" padding="sm" class="flex flex-col gap-2" data-test="interview-question">
    <div class="flex flex-wrap gap-1.5">
      <AppBadge :label="t.cv.interview.kinds[question.kind]" />
      <AppBadge v-if="question.source" :label="t.cv.interview.sourceLabels[question.source]" :tone="question.source === 'ad' ? 'accent' : 'neutral'" data-test="question-source" />
    </div>
    <p class="m-0 text-[15px] font-bold">{{ question.text }}</p>
    <p v-if="question.why" class="m-0 text-[13px] font-medium text-muted">{{ question.why }}</p>

    <div v-if="question.answer.length" class="flex flex-col gap-1" data-test="question-answer">
      <SectionLabel>{{ t.cv.interview.suggested }}</SectionLabel>
      <ClaimSentences :sentences="question.answer" :busy="busy" @refuse="$emit('refuse', $event)" />
    </div>

    <div v-if="story" class="flex flex-wrap items-center gap-2" data-test="question-story">
      <RouterLink v-if="storyAt" :to="storyAt" class="text-[13px] font-bold text-crashr-400 hover:underline">{{ t.cv.interview.usesStory(story) }}</RouterLink>
      <span v-else class="text-[13px] font-bold">{{ t.cv.interview.usesStory(story) }}</span>
      <AppBadge v-if="question.fit !== 'none'" :label="t.cv.interview.fits[question.fit]" :tone="question.fit === 'strong' ? 'success' : 'warning'" />
    </div>
    <template v-else>
      <span class="text-[13px] font-semibold text-warning">{{ t.cv.interview.noStory }}</span>
      <MissingFactCard v-if="missing && profile" :question="missing.question" :hint="missing.hint" :about="missing.about" :profile="profile" />
    </template>
  </AppCard>
</template>
