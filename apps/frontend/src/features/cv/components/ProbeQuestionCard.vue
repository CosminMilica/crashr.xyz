<script setup lang="ts">
import AppButton from '@/features/common/components/AppButton.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import { t } from '@/features/common/i18n'
import { NOTE_LIMITS } from '@/features/profile/api/profile.schema'
import StatusTag from './StatusTag.vue'
import type { ProbeQuestion } from '../api/cv.schema'

/** What the person did with the question: added an answer (kept at `where`), skipped it, or nothing yet. */
export type ProbeAnswer = { status: 'added', text: string, where: string } | { status: 'skipped' } | undefined

defineProps<{
  item: ProbeQuestion
  answer: ProbeAnswer
  draft: string
  canAdd: boolean
  saving?: boolean
  error?: string
  addLabel: string
}>()
const emit = defineEmits<{ 'update:draft': [value: string], 'add': [], 'skip': [], 'undo': [] }>()
</script>

<template>
  <AppCard padding="sm" class="flex flex-col gap-2" data-test="probe">
    <div class="flex items-center justify-between gap-2">
      <SectionLabel as="span" tone="accent">{{ item.theme }}</SectionLabel>
      <StatusTag v-if="answer?.status === 'added'" :label="t.cv.cards.added" tone="added" />
      <StatusTag v-else-if="answer" :label="t.cv.cards.skipped" tone="muted" />
    </div>
    <p v-if="item.about" class="m-0 border-s-2 border-ink-600 ps-2.5 text-[13px] leading-snug font-medium text-muted">{{ item.about }}</p>
    <h3 class="m-0 text-[15px] leading-snug font-bold">{{ item.question }}</h3>
    <template v-if="!answer">
      <p v-if="item.why" class="m-0 text-[13px] leading-snug font-medium text-muted">{{ item.why }}</p>
      <div v-if="item.choices.length" class="flex flex-wrap gap-1.5" role="group" :aria-label="t.cv.probe.choicesFor(item.question)">
        <AppButton
          v-for="choice in item.choices"
          :key="choice"
          :label="choice"
          :aria-pressed="draft === choice"
          :kind="draft === choice ? 'soft' : 'secondary'"
          size="sm"
          :class="draft === choice ? 'bg-ink-700' : ''"
          @click="emit('update:draft', choice)"
        />
      </div>
      <UTextarea
        :maxlength="NOTE_LIMITS.text"
        :model-value="draft"
        :aria-label="item.question"
        :placeholder="item.choices.length ? t.cv.probe.pickOrWrite : item.example"
        :rows="2"
        class="w-full"
        @update:model-value="(value: string) => emit('update:draft', String(value))"
      />
      <div class="flex items-center gap-2.5">
        <AppButton :label="addLabel" kind="primary" :disabled="!canAdd" :loading="saving" @click="emit('add')" />
        <AppButton :label="t.cv.cards.skip" @click="emit('skip')" />
      </div>
    </template>
    <template v-else-if="answer.status === 'added'">
      <p class="m-0 text-sm leading-snug font-medium">{{ answer.text }}</p>
      <p class="m-0 text-[13px] font-medium text-muted">{{ t.cv.cards.savedUnder(answer.where) }}</p>
      <AppButton :label="t.cv.cards.change" kind="link" size="sm" class="self-start" :loading="saving" @click="emit('undo')" />
    </template>
    <AppButton v-else :label="t.cv.cards.changeMind" kind="link" size="sm" class="self-start" @click="emit('undo')" />
    <p v-if="error" role="alert" class="m-0 text-sm font-bold text-error">{{ error }}</p>
  </AppCard>
</template>
