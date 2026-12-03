<script setup lang="ts">
import { computed, ref, watchEffect } from 'vue'
import { useRouter } from 'vue-router'
import { t } from '@/features/common/i18n'
import { useProfilePhoto, useProfileQuery } from '@/features/profile/composables/useProfile'
import type { TailoredEdit } from '../api/cv.schema'
import CvEditor from '../components/CvEditor.vue'
import { useEditTailored, useLatestCvQuery, useProfileEntries } from '../composables/useCv'

const props = defineProps<{ id: string }>()
const router = useRouter()
const { data: cv, isPending } = useLatestCvQuery(() => props.id)
const { data: profile, isPending: profilePending } = useProfileQuery()
const hasPhoto = computed(() => profile.value?.has_photo ?? false)
const photo = useProfilePhoto(hasPhoto)
const editTailored = useEditTailored(() => props.id)
const entries = useProfileEntries(() => cv.value?.id)
const profileContact = computed(() => (profile.value
  ? {
      email: profile.value.email,
      phone: profile.value.phone,
      place: [profile.value.city, profile.value.country].filter(part => part.trim()).join(', '),
      github: profile.value.github,
      linkedin: profile.value.linkedin,
      website: '',
    }
  : null))
const saveFailed = ref(false)

const back = () => router.push({ name: 'crashr-cv', params: { id: props.id } })

watchEffect(() => {
  if (!isPending.value && !cv.value?.tailored) void router.replace({ name: 'crashr-cv', params: { id: props.id } })
})

async function save(edit: TailoredEdit) {
  if (!cv.value) return
  saveFailed.value = false
  try {
    await editTailored.mutateAsync({ cvId: cv.value.id, edit })
    await back()
  }
  catch {
    saveFailed.value = true
  }
}
</script>

<template>
  <div class="mx-auto w-full max-w-[1320px]">
    <USkeleton v-if="isPending || profilePending || !cv?.tailored || entries.isPending.value" class="h-64 w-full" />
    <CvEditor
      v-else
      :key="cv.id"
      :document="cv.tailored"
      :subtitle="t.cv.cvPage.forJob(cv.job_title, cv.company)"
      :has-photo="hasPhoto"
      :entries="entries.data.value ?? null"
      :about="profile?.about ?? ''"
      :profile-contact="profileContact"
      :photo="photo"
      :saving="editTailored.isPending.value"
      :error="saveFailed ? t.cv.editor.saveFailed : ''"
      @save="save"
      @cancel="back"
    />
  </div>
</template>
