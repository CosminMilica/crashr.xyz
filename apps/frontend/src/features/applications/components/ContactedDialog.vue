<script setup lang="ts">
import { reactive, watch } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import SegmentedControl from '@/features/common/components/SegmentedControl.vue'
import { t } from '@/features/common/i18n'
import { CHANNELS, type Channel } from '../api/applications.schema'

const props = defineProps<{ open: boolean, subtitle: string }>()
const emit = defineEmits<{
  'update:open': [value: boolean]
  save: [contact: { channel: Channel, contact_note?: string, at?: string }, planInterview: boolean]
}>()

const pad = (n: number) => String(n).padStart(2, '0')
const today = () => {
  const now = new Date()
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`
}
const form = reactive({ channel: 'email' as Channel, day: today(), note: '', plan: true })
watch(() => props.open, (open) => {
  if (open) Object.assign(form, { channel: 'email', day: today(), note: '', plan: true })
})

function save() {
  // An earlier day is kept at its noon, so it stays that day in every time zone near ours.
  const at = form.day && form.day !== today() ? new Date(`${form.day}T12:00`).toISOString() : undefined
  emit('save', { channel: form.channel, contact_note: form.note.trim() || undefined, at }, form.plan)
  emit('update:open', false)
}
</script>

<template>
  <UModal :open="open" :title="t.applications.contactedDialog.title" :description="subtitle" @update:open="emit('update:open', $event)">
    <template #body>
      <form id="contacted-form" class="flex flex-col gap-4" data-test="contacted-dialog" @submit.prevent="save">
        <div class="flex flex-col gap-1.5">
          <span id="contacted-how" class="text-[13px] font-extrabold text-toned">{{ t.applications.contactedDialog.how }}</span>
          <SegmentedControl
            v-model="form.channel"
            :options="CHANNELS.map(channel => ({ value: channel, label: t.applications.channels[channel] }))"
            :label="t.applications.contactedDialog.how"
            aria-labelledby="contacted-how"
            block
            class="flex-wrap"
          />
        </div>
        <UFormField :label="t.applications.contactedDialog.when">
          <UInput v-model="form.day" type="date" :max="today()" class="w-full" />
        </UFormField>
        <UFormField :label="t.applications.contactedDialog.note">
          <UTextarea v-model="form.note" :placeholder="t.applications.contactedDialog.notePlaceholder" :rows="3" maxlength="1000" class="w-full" />
        </UFormField>
        <UCheckbox v-model="form.plan" :label="t.applications.contactedDialog.planInterview" />
      </form>
    </template>
    <template #footer>
      <div class="flex w-full justify-end gap-2.5">
        <AppButton :label="t.applications.contactedDialog.cancel" @click="emit('update:open', false)" />
        <AppButton kind="primary" type="submit" form="contacted-form" :label="t.applications.contactedDialog.save" />
      </div>
    </template>
  </UModal>
</template>
