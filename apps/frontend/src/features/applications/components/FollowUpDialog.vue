<script setup lang="ts">
import { reactive, watch } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import SegmentedControl from '@/features/common/components/SegmentedControl.vue'
import { t } from '@/features/common/i18n'
import { CHANNELS, type Channel, type FollowUpInput } from '../api/applications.schema'

const props = defineProps<{ open: boolean, subtitle: string, saving?: boolean, error?: string }>()
const emit = defineEmits<{ 'update:open': [value: boolean], save: [input: FollowUpInput] }>()

const pad = (n: number) => String(n).padStart(2, '0')
const today = () => {
  const now = new Date()
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`
}
const form = reactive({ channel: 'email' as Channel, day: today(), note: '' })
watch(() => props.open, (open) => {
  if (open) Object.assign(form, { channel: 'email', day: today(), note: '' })
})

function save() {
  // An earlier day is kept at its noon, so it stays that day in every time zone near ours.
  const sentAt = form.day && form.day !== today() ? new Date(`${form.day}T12:00`).toISOString() : undefined
  emit('save', { channel: form.channel, ...(sentAt ? { sent_at: sentAt } : {}), ...(form.note.trim() ? { note: form.note.trim() } : {}) })
}
</script>

<template>
  <UModal :open="open" :title="t.applications.followUpDialog.title" :description="subtitle" @update:open="emit('update:open', $event)">
    <template #body>
      <form id="follow-up-form" class="flex flex-col gap-4" data-test="follow-up-dialog" @submit.prevent="save">
        <div class="flex flex-col gap-1.5">
          <span id="follow-up-how" class="text-[13px] font-extrabold text-toned">{{ t.applications.followUpDialog.how }}</span>
          <SegmentedControl
            v-model="form.channel"
            :options="CHANNELS.map(channel => ({ value: channel, label: t.applications.channels[channel] }))"
            :label="t.applications.followUpDialog.how"
            aria-labelledby="follow-up-how"
            block
            class="flex-wrap"
          />
        </div>
        <UFormField :label="t.applications.followUpDialog.when">
          <UInput v-model="form.day" type="date" :max="today()" class="w-full" />
        </UFormField>
        <UFormField :label="t.applications.followUpDialog.note">
          <UTextarea v-model="form.note" :placeholder="t.applications.followUpDialog.notePlaceholder" :rows="3" maxlength="1000" class="w-full" />
        </UFormField>
        <p v-if="error" role="alert" class="m-0 text-sm font-semibold text-error">{{ error }}</p>
      </form>
    </template>
    <template #footer>
      <div class="flex w-full justify-end gap-2.5">
        <AppButton :label="t.applications.followUpDialog.cancel" @click="emit('update:open', false)" />
        <AppButton kind="primary" type="submit" form="follow-up-form" :label="t.applications.followUpDialog.save" :loading="saving" />
      </div>
    </template>
  </UModal>
</template>
