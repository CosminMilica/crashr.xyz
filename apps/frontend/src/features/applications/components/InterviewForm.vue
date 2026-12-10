<script setup lang="ts">
import { reactive, ref } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import SegmentedControl from '@/features/common/components/SegmentedControl.vue'
import { t } from '@/features/common/i18n'
import { FORMATS, ROUNDS, type Interview, type InterviewInput } from '../api/applications.schema'

const props = defineProps<{ interview?: Interview | null, saving?: boolean, error?: string }>()
const emit = defineEmits<{ save: [input: InterviewInput], cancel: [] }>()

const LENGTHS = [15, 30, 45, 60, 90, 120]
const pad = (n: number) => String(n).padStart(2, '0')
const start = props.interview ? new Date(props.interview.starts_at) : null

const form = reactive({
  round: props.interview?.round ?? 'hr',
  format: props.interview?.format ?? 'video',
  date: start ? `${start.getFullYear()}-${pad(start.getMonth() + 1)}-${pad(start.getDate())}` : '',
  time: start ? `${pad(start.getHours())}:${pad(start.getMinutes())}` : '',
  minutes: props.interview?.minutes ?? 60,
  place: props.interview?.place ?? '',
  withWhom: props.interview?.with_whom ?? '',
  notes: props.interview?.notes ?? '',
})
const missing = ref(false)

function save() {
  const at = new Date(`${form.date}T${form.time}`)
  missing.value = !form.date || !form.time || Number.isNaN(at.getTime())
  if (missing.value) return
  emit('save', {
    round: form.round,
    format: form.format,
    starts_at: at.toISOString(),
    minutes: form.minutes,
    place: form.place.trim() || null,
    with_whom: form.withWhom.trim() || null,
    notes: form.notes.trim() || null,
  })
}
</script>

<template>
  <AppCard as="form" tone="accent" class="flex flex-col gap-3.5" :aria-label="interview ? t.applications.interviewForm.editTitle : t.applications.interviewForm.title" data-test="interview-form" @submit.prevent="save">
    <b class="text-[15px]">{{ interview ? t.applications.interviewForm.editTitle : t.applications.interviewForm.title }}</b>
    <div class="flex flex-col gap-1.5">
      <span :id="`round-${interview?.id ?? 'new'}`" class="text-[13px] font-extrabold text-toned">{{ t.applications.interviewForm.round }}</span>
      <SegmentedControl
        v-model="form.round"
        :options="ROUNDS.map(round => ({ value: round, label: t.applications.rounds[round] }))"
        :label="t.applications.interviewForm.round"
        :aria-labelledby="`round-${interview?.id ?? 'new'}`"
        size="sm"
        block
        class="flex-wrap"
      />
    </div>
    <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-3">
      <UFormField :label="t.applications.interviewForm.date">
        <UInput v-model="form.date" type="date" class="w-full" data-test="interview-date" />
      </UFormField>
      <UFormField :label="t.applications.interviewForm.time">
        <UInput v-model="form.time" type="time" class="w-full" data-test="interview-time" />
      </UFormField>
      <UFormField :label="t.applications.interviewForm.length">
        <USelect v-model="form.minutes" :items="LENGTHS.map(value => ({ value, label: t.applications.length(value) }))" class="w-full" />
      </UFormField>
    </div>
    <div class="flex flex-col gap-1.5">
      <span :id="`format-${interview?.id ?? 'new'}`" class="text-[13px] font-extrabold text-toned">{{ t.applications.interviewForm.format }}</span>
      <SegmentedControl
        v-model="form.format"
        :options="FORMATS.map(format => ({ value: format, label: t.applications.formats[format], icon: { video: 'i-lucide-video', phone: 'i-lucide-phone', onsite: 'i-lucide-map-pin' }[format] }))"
        :label="t.applications.interviewForm.format"
        :aria-labelledby="`format-${interview?.id ?? 'new'}`"
        size="sm"
        block
        class="flex-wrap"
      />
    </div>
    <UFormField :label="t.applications.interviewForm.place">
      <UInput v-model="form.place" :placeholder="t.applications.interviewForm.placePlaceholder" maxlength="300" class="w-full" />
    </UFormField>
    <UFormField :label="t.applications.interviewForm.with">
      <UInput v-model="form.withWhom" :placeholder="t.applications.interviewForm.withPlaceholder" maxlength="300" class="w-full" />
    </UFormField>
    <UFormField :label="t.applications.interviewForm.notes">
      <UTextarea v-model="form.notes" :placeholder="t.applications.interviewForm.notesPlaceholder" :rows="3" maxlength="4000" class="w-full" />
    </UFormField>
    <p v-if="missing || error" role="alert" class="m-0 text-sm font-bold text-error">{{ missing ? t.applications.interviewForm.needWhen : error }}</p>
    <div class="flex justify-end gap-2.5">
      <AppButton type="button" :label="t.applications.interviewForm.cancel" @click="emit('cancel')" />
      <AppButton kind="primary" type="submit" :label="t.applications.interviewForm.save" :loading="saving" />
    </div>
  </AppCard>
</template>
