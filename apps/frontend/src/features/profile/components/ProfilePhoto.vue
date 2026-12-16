<script setup lang="ts">
import { computed, ref } from 'vue'
import { useToast } from '@nuxt/ui/composables'
import { t } from '@/features/common/i18n'
import type { Profile } from '../api/profile.schema'
import { useProfileMutations, useProfilePhoto } from '../composables/useProfile'
import { squarePhoto } from '../photo'
import { initialsOf } from '../readiness'

/** The person's photo, or their initials, where they add, change or remove it. */
const props = defineProps<{ profile: Profile }>()
const { setPhoto, removePhoto } = useProfileMutations()
const photo = useProfilePhoto(() => props.profile.has_photo)
const initials = computed(() => initialsOf(props.profile.name))
const picker = ref<HTMLInputElement | null>(null)
const toast = useToast()

async function pick(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  let square: Blob
  try {
    square = await squarePhoto(file)
  }
  catch {
    toast.add({ title: t.value.profile.about.photoFailed, color: 'error', icon: 'i-lucide-circle-x' })
    return
  }
  setPhoto.mutate(square)
}

const menu = computed(() => [
  { label: t.value.profile.about.changePhoto, icon: 'i-lucide-image-up', onSelect: () => picker.value?.click() },
  { label: t.value.profile.about.removePhoto, icon: 'i-lucide-trash-2', color: 'error' as const, onSelect: () => removePhoto.mutate(undefined) },
])
const busy = computed(() => setPhoto.isPending.value || removePhoto.isPending.value)
</script>

<template>
  <div class="relative size-14 shrink-0" data-test="photo-field">
    <UDropdownMenu v-if="profile.has_photo" :items="menu" :content="{ align: 'start' }">
      <button type="button" class="group relative block size-14 cursor-pointer overflow-hidden rounded-[14px]" :aria-label="t.profile.about.photo" data-test="photo-button">
        <img v-if="photo" :src="photo" :alt="t.profile.about.photoAlt" class="size-full object-cover" data-test="photo">
        <span v-else class="flex size-full items-center justify-center bg-crashr-600" />
        <span class="absolute inset-0 hidden items-center justify-center bg-black/45 text-white group-hover:flex group-focus-visible:flex" aria-hidden="true">
          <UIcon name="i-lucide-camera" class="size-5" />
        </span>
      </button>
    </UDropdownMenu>
    <UTooltip v-else :text="t.profile.about.photoHint">
      <button
        type="button"
        class="group relative flex size-14 cursor-pointer items-center justify-center rounded-[14px] bg-crashr-600 text-xl font-extrabold text-white"
        :aria-label="t.profile.about.uploadPhoto"
        data-test="avatar"
        @click="picker?.click()"
      >
        <span v-if="initials" aria-hidden="true">{{ initials }}</span>
        <UIcon v-else name="i-lucide-user" class="size-7" />
        <span class="absolute -right-1.5 -bottom-1.5 flex size-6 items-center justify-center rounded-full bg-elevated text-highlighted ring-2 ring-(--ui-bg) group-hover:bg-accented" aria-hidden="true">
          <UIcon name="i-lucide-camera" class="size-3.5" />
        </span>
      </button>
    </UTooltip>
    <span v-if="busy" class="absolute inset-0 flex items-center justify-center rounded-[14px] bg-black/45 text-white" aria-hidden="true">
      <UIcon name="i-lucide-loader-circle" class="size-5 animate-spin" />
    </span>
    <input ref="picker" type="file" accept="image/jpeg,image/png" class="hidden" :aria-label="t.profile.about.uploadPhoto" @change="pick">
  </div>
</template>
