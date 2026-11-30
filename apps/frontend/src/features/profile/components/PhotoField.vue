<script setup lang="ts">
import { ref } from 'vue'
import { t } from '@/features/common/i18n'
import type { Profile } from '../api/profile.schema'
import { useProfileMutations, useProfilePhoto } from '../composables/useProfile'
import { squarePhoto } from '../photo'

const props = defineProps<{ profile: Profile }>()
const { setPhoto, removePhoto } = useProfileMutations()
const photo = useProfilePhoto(() => props.profile.has_photo)
const picker = ref<HTMLInputElement | null>(null)
const failed = ref(false)

async function pick(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  failed.value = false
  try {
    await setPhoto.mutateAsync(await squarePhoto(file))
  }
  catch {
    failed.value = true
  }
}
</script>

<template>
  <div class="flex items-center gap-3" data-test="photo-field">
    <img v-if="photo" :src="photo" :alt="t.profile.about.photoAlt" class="size-16 shrink-0 rounded-md object-cover" data-test="photo">
    <span v-else class="flex size-16 shrink-0 items-center justify-center rounded-md bg-accented text-muted" aria-hidden="true">
      <UIcon name="i-lucide-user" class="size-7" />
    </span>
    <div class="flex min-w-0 flex-col gap-1.5">
      <span class="text-sm font-bold">{{ t.profile.about.photo }}</span>
      <span class="text-[13px] leading-snug font-medium text-muted">{{ t.profile.about.photoHint }}</span>
      <div class="flex flex-wrap gap-2">
        <UButton
          :label="profile.has_photo ? t.profile.about.changePhoto : t.profile.about.uploadPhoto"
          :loading="setPhoto.isPending.value"
          size="sm"
          color="neutral"
          variant="outline"
          @click="picker?.click()"
        />
        <UButton v-if="profile.has_photo" :label="t.profile.about.removePhoto" size="sm" color="neutral" variant="ghost" @click="removePhoto.mutate(undefined)" />
      </div>
      <p v-if="failed" role="alert" class="m-0 text-[13px] font-bold text-error">{{ t.profile.about.photoFailed }}</p>
    </div>
    <input ref="picker" type="file" accept="image/jpeg,image/png" class="hidden" :aria-label="t.profile.about.uploadPhoto" @change="pick">
  </div>
</template>
