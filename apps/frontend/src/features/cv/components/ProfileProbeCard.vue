<script setup lang="ts">
import { computed, ref } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import { t } from '@/features/common/i18n'
import type { Profile } from '@/features/profile/api/profile.schema'
import ProfileSection from '@/features/profile/components/ProfileSection.vue'
import { useProfileMutations } from '@/features/profile/composables/useProfile'
import { READY_PERCENT, readyForClaude } from '@/features/profile/readiness'
import { useProfileProbeQuery } from '../composables/useCv'
import { useAnswers } from '../composables/useAnswers'
import { useNotes } from '../composables/useNotes'
import ProbeQuestionCard from './ProbeQuestionCard.vue'

const props = defineProps<{ profile: Profile }>()
const open = ref(false)
const { patch } = useProfileMutations()
const asking = computed(() => props.profile.ask_profile_questions)
const ready = computed(() => readyForClaude(props.profile))
const probe = useProfileProbeQuery(() => asking.value && ready.value)
const asked = computed(() => (probe.data.value?.status === 'ready' ? probe.data.value.questions : []))
const answers = useAnswers(useNotes(() => props.profile))
const answered = computed(() => asked.value.filter((_, index) => answers.answer(`${index}`)).length)
const stage = computed(() => {
  if (!asking.value) return 'off'
  if (!ready.value || probe.data.value?.status === 'incomplete') return 'later'
  if (probe.data.value?.status === 'pending') return 'pending'
  return asked.value.length ? 'asking' : undefined
})
const summary = computed(() => ({
  off: t.value.cv.profileProbe.off,
  later: t.value.cv.profileProbe.later,
  pending: t.value.cv.profileProbe.readingShort,
  asking: `${answered.value}/${asked.value.length}`,
})[stage.value ?? 'asking'])
const dataTest = { off: 'profile-probe-off', later: 'profile-probe-later', pending: 'profile-probe-pending', asking: 'profile-probe' }
const setAsking = (value: boolean) => patch.mutate({ ask_profile_questions: value })
</script>

<template>
  <ProfileSection v-if="stage" v-model:open="open" :title="t.cv.profileProbe.title" icon="i-lucide-wand-sparkles" :summary="summary" :data-test="dataTest[stage]">
    <template v-if="stage === 'off'">
      <p class="m-0 text-[13px] leading-snug font-medium text-muted">{{ t.cv.profileProbe.stopped }}</p>
      <AppButton :label="t.cv.profileProbe.resume" class="self-start" @click="setAsking(true)" />
    </template>
    <p v-else-if="stage === 'later'" class="m-0 text-[13px] leading-snug font-medium text-muted">{{ t.profile.gate.questionsLater(READY_PERCENT) }}</p>
    <template v-else-if="stage === 'pending'">
      <p class="m-0 text-[13px] font-medium text-muted" aria-live="polite">{{ t.cv.profileProbe.reading }}</p>
      <USkeleton class="h-16 w-full rounded-[10px]" />
    </template>
    <template v-else>
      <p class="m-0 text-[13px] leading-snug font-medium text-muted">{{ t.cv.profileProbe.intro }}</p>
      <ProbeQuestionCard
        v-for="(item, index) in asked"
        :key="index"
        :item="item"
        :answer="answers.shown(`${index}`)"
        :draft="answers.draft(`${index}`)"
        :can-add="answers.canAdd(`${index}`)"
        :saving="answers.state.saving[index]"
        :error="answers.state.errors[index]"
        :add-label="t.cv.cards.addToProfile"
        @update:draft="(value: string) => answers.setDraft(`${index}`, value)"
        @add="answers.add(`${index}`, item.place)"
        @skip="answers.skip(`${index}`)"
        @undo="answers.undo(`${index}`)"
      />
    </template>
    <AppButton v-if="stage !== 'off'" kind="ghost" icon="i-lucide-bell-off" :label="t.cv.profileProbe.stop" class="self-start" @click="setAsking(false)" />
  </ProfileSection>
</template>
