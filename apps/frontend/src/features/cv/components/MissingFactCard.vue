<script setup lang="ts">
import { computed, ref } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import { t } from '@/features/common/i18n'
import type { Profile } from '@/features/profile/api/profile.schema'
import { OTHER, useNotes, type Place } from '../composables/useNotes'
import RolePicker from './RolePicker.vue'

/** A likely question the profile cannot answer yet: the person's answer becomes a note of the role it is about. */
const props = defineProps<{ question: string, hint: string, about: string, profile: Profile }>()
const notes = useNotes(() => props.profile)
const text = ref('')
const place = ref<Place>(props.about && notes.entryOf(props.about) ? props.about : OTHER)
const saved = ref('')
const failed = ref(false)
const saving = ref(false)

const choices = computed(() => [
  ...notes.experience.value.map(role => ({ id: `experience:${role.id}`, label: role.company || role.role })),
  ...notes.projects.value.map(project => ({ id: `projects:${project.id}`, label: project.name })),
  { id: OTHER, label: t.value.cv.where.yourNotes },
].map(choice => ({ ...choice, pressed: choice.id === place.value })))

async function save() {
  saving.value = true
  failed.value = false
  try {
    const kept = await notes.remember(place.value, text.value.trim(), [])
    saved.value = notes.whereLabel(kept.place)
    text.value = ''
  }
  catch {
    failed.value = true
  }
  finally {
    saving.value = false
  }
}
</script>

<template>
  <AppCard as="article" padding="sm" class="flex flex-col gap-2.5" data-test="missing-fact">
    <p class="m-0 text-[15px] font-bold">{{ question }}</p>
    <p v-if="hint" class="m-0 text-[13px] font-medium text-muted">{{ hint }}</p>
    <p v-if="saved" role="status" class="m-0 text-[13px] font-semibold text-success" data-test="missing-saved">{{ t.cv.interview.savedTo(saved) }}</p>
    <form v-else class="flex flex-col gap-2.5" @submit.prevent="save">
      <UTextarea v-model="text" :aria-label="t.cv.interview.answer" :placeholder="t.cv.interview.answer" autoresize :rows="2" maxlength="1000" class="w-full" />
      <RolePicker :choices="choices" :name="question" @pick="id => (place = id)" />
      <AppButton type="submit" kind="primary" :label="t.cv.interview.saveAnswer" :disabled="!text.trim()" :loading="saving" size="sm" class="self-start" />
      <p v-if="failed" role="alert" class="m-0 text-[13px] font-medium text-error">{{ t.cv.interview.saveFailed }}</p>
    </form>
  </AppCard>
</template>
