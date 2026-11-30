<script setup lang="ts">
import { reactive } from 'vue'
import { t } from '@/features/common/i18n'
import type { CvDocument, TailoredEdit } from '../api/cv.schema'
import { HEADINGS, sectionOrder, type CvSection } from '../language'

const props = defineProps<{ document: CvDocument, hasPhoto?: boolean, saving?: boolean, error?: string }>()
const emit = defineEmits<{ save: [edit: TailoredEdit], cancel: [] }>()

const shown: Record<CvSection, boolean> = {
  summary: true,
  skills: true,
  experience: props.document.experience.length > 0,
  projects: props.document.projects.length > 0,
  education: props.document.education.length > 0,
  certifications: props.document.certifications.length > 0,
  languages: Boolean(props.document.languages),
  additional: true,
}
const headings = HEADINGS[props.document.language]

const draft = reactive({
  headline: props.document.headline,
  summary: props.document.summary,
  skills: props.document.skills.join(', '),
  experience: props.document.experience.map(role => [...role.bullets]),
  projects: props.document.projects.map(project => [...project.bullets]),
  additional: props.document.additional.join('\n'),
  sections: sectionOrder(props.document.sections ?? []).filter(name => shown[name]),
  experienceOrder: props.document.experience.map((_, index) => index),
  projectsOrder: props.document.projects.map((_, index) => index),
  photo: props.document.photo && props.hasPhoto,
})

const titles = {
  experience: props.document.experience.map(role => role.role),
  projects: props.document.projects.map(project => project.name),
}

/** Moves the item at `at` one place up (-1) or down (1). */
function move<T>(list: T[], at: number, by: -1 | 1) {
  const to = at + by
  if (to < 0 || to >= list.length) return
  ;[list[at], list[to]] = [list[to]!, list[at]!]
}

function save() {
  emit('save', {
    headline: draft.headline,
    summary: draft.summary,
    skills: draft.skills.split(',').map(skill => skill.trim()).filter(Boolean),
    experience: draft.experience,
    projects: draft.projects,
    additional: draft.additional.split('\n').map(line => line.trim()).filter(Boolean),
    sections: sectionOrder(draft.sections),
    experience_order: draft.experienceOrder,
    projects_order: draft.projectsOrder,
    photo: draft.photo,
  })
}
</script>

<template>
  <form class="flex flex-col gap-4 rounded-xl border border-default p-5" :aria-label="t.cv.editor.label" data-test="cv-editor" @submit.prevent="save">
    <p class="m-0 text-[13px] leading-snug font-medium text-muted">{{ t.cv.editor.hint }}</p>
    <fieldset class="m-0 flex flex-col gap-1 border-0 p-0" data-test="section-order">
      <legend class="mb-1.5 text-sm font-extrabold">{{ t.cv.editor.order }}</legend>
      <div v-for="(name, at) in draft.sections" :key="name" class="flex items-center gap-1 rounded-lg bg-accented px-3 py-1">
        <span class="flex-1 text-sm font-bold">{{ headings[name] }}</span>
        <UButton
          icon="i-lucide-arrow-up" color="neutral" variant="ghost" size="sm" :disabled="at === 0"
          :aria-label="t.cv.editor.moveUp(headings[name])" @click="move(draft.sections, at, -1)"
        />
        <UButton
          icon="i-lucide-arrow-down" color="neutral" variant="ghost" size="sm" :disabled="at === draft.sections.length - 1"
          :aria-label="t.cv.editor.moveDown(headings[name])" @click="move(draft.sections, at, 1)"
        />
      </div>
    </fieldset>
    <div class="flex flex-col gap-1" data-test="photo-toggle">
      <USwitch v-model="draft.photo" :label="t.cv.editor.photo" :disabled="!hasPhoto" />
      <span class="text-[13px] leading-snug font-medium text-muted">{{ hasPhoto ? t.cv.editor.photoNote : t.cv.editor.photoMissing }}</span>
    </div>
    <UFormField :label="t.cv.editor.headline">
      <UInput v-model="draft.headline" maxlength="160" class="w-full" />
    </UFormField>
    <UFormField :label="t.cv.editor.summary">
      <UTextarea v-model="draft.summary" :rows="4" autoresize maxlength="1200" class="w-full" />
    </UFormField>
    <UFormField :label="t.cv.editor.skills" :help="t.cv.editor.skillsHint">
      <UTextarea v-model="draft.skills" :rows="2" autoresize class="w-full" />
    </UFormField>
    <template v-for="key in (['experience', 'projects'] as const)" :key="key">
      <fieldset
        v-for="(index, place) in (key === 'experience' ? draft.experienceOrder : draft.projectsOrder)"
        :key="`${key}-${index}`"
        class="m-0 flex flex-col gap-2 border-0 p-0"
        :data-test="`entry-${key}`"
      >
        <legend class="mb-1.5 flex w-full items-center gap-1 text-sm font-extrabold">
          <span class="flex-1">{{ titles[key][index] }}</span>
          <UButton
            icon="i-lucide-arrow-up" color="neutral" variant="ghost" size="sm" :disabled="place === 0"
            :aria-label="t.cv.editor.moveUp(titles[key][index]!)"
            @click="move(key === 'experience' ? draft.experienceOrder : draft.projectsOrder, place, -1)"
          />
          <UButton
            icon="i-lucide-arrow-down" color="neutral" variant="ghost" size="sm"
            :disabled="place === (key === 'experience' ? draft.experienceOrder : draft.projectsOrder).length - 1"
            :aria-label="t.cv.editor.moveDown(titles[key][index]!)"
            @click="move(key === 'experience' ? draft.experienceOrder : draft.projectsOrder, place, 1)"
          />
        </legend>
        <div v-for="(_, at) in draft[key][index]" :key="at" class="flex items-start gap-1">
          <UTextarea
            v-model="draft[key][index]![at]"
            :aria-label="t.cv.editor.bullet(at + 1, titles[key][index]!)"
            :rows="2"
            autoresize
            maxlength="400"
            class="min-w-0 flex-1"
          />
          <div class="flex flex-col">
            <UButton
              icon="i-lucide-arrow-up" color="neutral" variant="ghost" size="xs" :disabled="at === 0"
              :aria-label="t.cv.editor.moveUp(t.cv.editor.bullet(at + 1, titles[key][index]!))" @click="move(draft[key][index]!, at, -1)"
            />
            <UButton
              icon="i-lucide-arrow-down" color="neutral" variant="ghost" size="xs" :disabled="at === draft[key][index]!.length - 1"
              :aria-label="t.cv.editor.moveDown(t.cv.editor.bullet(at + 1, titles[key][index]!))" @click="move(draft[key][index]!, at, 1)"
            />
          </div>
          <UButton
            icon="i-lucide-x"
            color="neutral"
            variant="ghost"
            :aria-label="t.cv.editor.removeBullet(at + 1, titles[key][index]!)"
            @click="draft[key][index]!.splice(at, 1)"
          />
        </div>
        <UButton :label="t.cv.editor.addBullet" icon="i-lucide-plus" color="neutral" variant="ghost" size="sm" class="self-start" @click="draft[key][index]!.push('')" />
      </fieldset>
    </template>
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
