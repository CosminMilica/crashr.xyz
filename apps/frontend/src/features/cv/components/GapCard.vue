<script setup lang="ts">
import { computed } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import { t } from '@/features/common/i18n'
import { NOTE_LIMITS } from '@/features/profile/api/profile.schema'
import type { PrepQuestions } from '../api/cv.schema'
import { gapKey, type Prep } from '../composables/usePrep'
import RolePicker from './RolePicker.vue'
import StatusTag from './StatusTag.vue'

const props = defineProps<{ gap: PrepQuestions['gaps'][number], prep: Prep, inSkills: boolean }>()
defineEmits<{ addSkill: [skill: string] }>()
const key = computed(() => gapKey(props.gap.skill))
const answers = computed(() => props.prep.answers)
const answer = computed(() => answers.value.answer(key.value))
</script>

<template>
  <AppCard padding="sm" class="flex flex-col gap-2" data-test="gap">
    <div class="flex items-center justify-between gap-2">
      <h3 class="m-0 text-[17px] font-extrabold tracking-tight">{{ gap.skill }}</h3>
      <StatusTag v-if="!answer" :label="t.cv.cards.missing" tone="missing" />
      <StatusTag v-else-if="answer.status === 'added'" :label="t.cv.cards.added" tone="added" />
      <StatusTag v-else :label="t.cv.cards.skipped" tone="muted" />
    </div>
    <template v-if="!answer">
      <p class="m-0 text-[13px] leading-snug font-medium text-muted">{{ t.cv.gap.ask(gap.skill) }}</p>
      <UTextarea
        :maxlength="NOTE_LIMITS.text"
        :model-value="answers.draft(key)"
        :aria-label="t.cv.cards.experienceWith(gap.skill)"
        :placeholder="t.cv.gap.example(gap.skill, gap.example)"
        :rows="3"
        class="w-full"
        @update:model-value="(value: string) => answers.setDraft(key, String(value))"
      />
      <RolePicker :name="gap.skill" :choices="prep.roleChoices(key)" @pick="id => prep.pickRole(key, id)" />
      <div class="flex items-center gap-2.5">
        <AppButton :label="t.cv.cards.addToCv" kind="primary" :disabled="!answers.canAdd(key)" :loading="answers.state.saving[key]" @click="prep.addGap(gap.skill)" />
        <AppButton :label="t.cv.cards.skip" @click="answers.skip(key)" />
      </div>
    </template>
    <template v-else-if="answer.status === 'added'">
      <p class="m-0 text-sm leading-snug font-medium">{{ answers.textOf(key) }}</p>
      <p class="m-0 text-[13px] font-medium text-muted">{{ t.cv.cards.savedUnder(answers.savedUnder(key)) }}</p>
      <div class="flex flex-wrap items-center gap-3">
        <span v-if="inSkills" class="text-[13px] font-bold text-crashr-300">{{ t.cv.gap.inSkills }}</span>
        <AppButton v-else :label="t.cv.gap.alsoAdd(gap.skill)" size="sm" @click="$emit('addSkill', gap.skill)" />
        <AppButton :label="t.cv.cards.change" kind="link" size="sm" :loading="answers.state.saving[key]" @click="answers.undo(key)" />
      </div>
    </template>
    <AppButton v-else :label="t.cv.cards.changeMind" kind="link" size="sm" class="self-start" @click="answers.undo(key)" />
    <p v-if="answers.state.errors[key]" role="alert" class="m-0 text-sm font-bold text-error">{{ answers.state.errors[key] }}</p>
  </AppCard>
</template>
