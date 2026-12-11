<script setup lang="ts">
import { computed } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import { t } from '@/features/common/i18n'
import { NOTE_LIMITS } from '@/features/profile/api/profile.schema'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import type { PrepQuestions } from '../api/cv.schema'
import { claimKey, type Prep } from '../composables/usePrep'
import RolePicker from './RolePicker.vue'
import StatusTag from './StatusTag.vue'

const props = defineProps<{ claim: PrepQuestions['responsibilities'][number], prep: Prep }>()
const key = computed(() => claimKey(props.claim.index))
const answers = computed(() => props.prep.answers)
const answer = computed(() => answers.value.answer(key.value))
const suggestions = computed(() => props.prep.suggestionsFor(props.claim.text))
const question = computed(() => t.value.cv.claim.question(props.claim.text, props.claim.question))
const statusLabel = computed(() => {
  const words = t.value.cv.cards
  return { added: words.added, picked: words.fromProfile, skipped: words.leftOut }[answer.value?.status ?? 'skipped']
})
</script>

<template>
  <AppCard padding="sm" class="flex flex-col gap-2" data-test="claim">
    <h3 class="m-0 text-sm leading-snug font-bold">{{ question }}</h3>
    <template v-if="!answer">
      <div v-if="suggestions.length" class="flex flex-col gap-1.5" role="group" :aria-label="t.cv.claim.fromProfileFor(question)">
        <SectionLabel as="span">{{ t.cv.cards.fromProfile }}</SectionLabel>
        <button
          v-for="suggestion in suggestions"
          :key="suggestion.text"
          type="button"
          :aria-pressed="false"
          class="flex min-h-11 items-start gap-2 rounded-lg border border-default px-3 py-2 text-left text-[13px] font-medium hover:bg-accented"
          @click="answers.pick(key, suggestion.text)"
        >
          <UIcon name="i-lucide-check" class="mt-0.5 size-3.5 shrink-0 text-crashr-400" />
          <span><span class="font-bold">{{ suggestion.label }}:</span> {{ suggestion.text }}</span>
        </button>
      </div>
      <UTextarea
        :maxlength="NOTE_LIMITS.text"
        :model-value="answers.draft(key)"
        :aria-label="t.cv.claim.whatDid"
        :placeholder="t.cv.claim.placeholder"
        :rows="3"
        class="w-full"
        @update:model-value="(value: string) => answers.setDraft(key, String(value))"
      />
      <AppButton
        v-if="!answers.draft(key).trim()"
        :label="t.cv.claim.prefill"
        kind="link"
        size="sm"
        class="self-start text-crashr-400"
        @click="answers.setDraft(key, claim.prefill)"
      />
      <RolePicker :name="question" :choices="prep.roleChoices(key)" @pick="id => prep.pickRole(key, id)" />
      <div class="flex flex-wrap items-center gap-2.5">
        <AppButton :label="t.cv.cards.addToCv" kind="primary" :disabled="!answers.canAdd(key)" :loading="answers.state.saving[key]" @click="prep.claimYes(claim.index)" />
        <AppButton :label="t.cv.claim.notReally" @click="answers.skip(key)" />
      </div>
    </template>
    <template v-else>
      <div class="flex items-center justify-between gap-2">
        <StatusTag :label="statusLabel" :tone="answer.status === 'skipped' ? 'muted' : 'added'" />
        <AppButton :label="t.cv.cards.change" kind="link" size="sm" :loading="answers.state.saving[key]" @click="answers.undo(key)" />
      </div>
      <template v-if="answer.status !== 'skipped'">
        <p class="m-0 text-sm leading-snug font-medium">{{ answers.textOf(key) }}</p>
        <p v-if="answer.status === 'added'" class="m-0 text-[13px] font-medium text-muted">{{ t.cv.cards.savedUnder(answers.savedUnder(key)) }}</p>
      </template>
    </template>
    <p v-if="answers.state.errors[key]" role="alert" class="m-0 text-sm font-bold text-error">{{ answers.state.errors[key] }}</p>
  </AppCard>
</template>
