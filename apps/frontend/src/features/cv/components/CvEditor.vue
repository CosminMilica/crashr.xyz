<script setup lang="ts">
import { reactive } from 'vue'
import { t } from '@/features/common/i18n'
import type { CvDocument, TailoredEdit } from '../api/cv.schema'

const props = defineProps<{ document: CvDocument, saving?: boolean, error?: string }>()
const emit = defineEmits<{ save: [edit: TailoredEdit], cancel: [] }>()

const draft = reactive({
  headline: props.document.headline,
  summary: props.document.summary,
  skills: props.document.skills.join(', '),
  experience: props.document.experience.map(role => [...role.bullets]),
  projects: props.document.projects.map(project => [...project.bullets]),
  additional: props.document.additional.join('\n'),
})

const entries = [
  ...props.document.experience.map((role, index) => ({ key: 'experience' as const, index, title: role.role })),
  ...props.document.projects.map((project, index) => ({ key: 'projects' as const, index, title: project.name })),
]

function save() {
  emit('save', {
    headline: draft.headline,
    summary: draft.summary,
    skills: draft.skills.split(',').map(skill => skill.trim()).filter(Boolean),
    experience: draft.experience,
    projects: draft.projects,
    additional: draft.additional.split('\n').map(line => line.trim()).filter(Boolean),
  })
}
</script>

<template>
  <form class="flex flex-col gap-4 rounded-xl border border-default p-5" :aria-label="t.cv.editor.label" data-test="cv-editor" @submit.prevent="save">
    <p class="m-0 text-[13px] leading-snug font-medium text-muted">{{ t.cv.editor.hint }}</p>
    <UFormField :label="t.cv.editor.headline">
      <UInput v-model="draft.headline" maxlength="160" class="w-full" />
    </UFormField>
    <UFormField :label="t.cv.editor.summary">
      <UTextarea v-model="draft.summary" :rows="4" autoresize maxlength="1200" class="w-full" />
    </UFormField>
    <UFormField :label="t.cv.editor.skills" :help="t.cv.editor.skillsHint">
      <UTextarea v-model="draft.skills" :rows="2" autoresize class="w-full" />
    </UFormField>
    <fieldset v-for="entry in entries" :key="`${entry.key}-${entry.index}`" class="m-0 flex flex-col gap-2 border-0 p-0">
      <legend class="mb-1.5 text-sm font-extrabold">{{ entry.title }}</legend>
      <div v-for="(_, at) in draft[entry.key][entry.index]" :key="at" class="flex items-start gap-2">
        <UTextarea
          v-model="draft[entry.key][entry.index]![at]"
          :aria-label="t.cv.editor.bullet(at + 1, entry.title)"
          :rows="2"
          autoresize
          maxlength="400"
          class="min-w-0 flex-1"
        />
        <UButton
          icon="i-lucide-x"
          color="neutral"
          variant="ghost"
          :aria-label="t.cv.editor.removeBullet(at + 1, entry.title)"
          @click="draft[entry.key][entry.index]!.splice(at, 1)"
        />
      </div>
      <UButton :label="t.cv.editor.addBullet" icon="i-lucide-plus" color="neutral" variant="ghost" size="sm" class="self-start" @click="draft[entry.key][entry.index]!.push('')" />
    </fieldset>
    <UFormField :label="t.cv.editor.additional" :help="t.cv.editor.additionalHint">
      <UTextarea v-model="draft.additional" :rows="2" autoresize class="w-full" />
    </UFormField>
    <p v-if="error" role="alert" class="m-0 text-sm font-bold text-error">{{ error }}</p>
    <div class="flex gap-2">
      <UButton type="submit" :label="t.cv.editor.save" :loading="saving" class="justify-center" />
      <UButton :label="t.cv.editor.cancel" color="neutral" variant="outline" @click="emit('cancel')" />
    </div>
  </form>
</template>
