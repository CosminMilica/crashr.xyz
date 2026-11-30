<script setup lang="ts">
import { reactive } from 'vue'
import { t } from '@/features/common/i18n'
import type { CvDocument, TailoredEdit } from '../api/cv.schema'
import { HEADINGS, sectionOrder, type CvSection } from '../language'
import SortableList from './SortableList.vue'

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

let next = 0
interface Bullet { id: number, text: string }
interface Entry { index: number, title: string, bullets: Bullet[] }
const entries = (list: { bullets: string[] }[], title: (index: number) => string): Entry[] =>
  list.map((entry, index) => ({ index, title: title(index), bullets: entry.bullets.map(text => ({ id: next++, text })) }))

const draft = reactive({
  headline: props.document.headline,
  summary: props.document.summary,
  skills: props.document.skills.join(', '),
  additional: props.document.additional.join('\n'),
  photo: props.document.photo && props.hasPhoto,
  sections: sectionOrder(props.document.sections ?? []).filter(name => shown[name]),
  experience: entries(props.document.experience, index => props.document.experience[index]!.role),
  projects: entries(props.document.projects, index => props.document.projects[index]!.name),
})

const readOnly: Partial<Record<CvSection, string[]>> = {
  education: props.document.education.map(item => [item.degree, item.meta].filter(Boolean).join(' · ')),
  certifications: props.document.certifications,
  languages: props.document.languages ? [props.document.languages] : [],
}

/** The bullets of each entry in the CV's own order of entries, as the service expects them. */
const byIndex = (list: Entry[]) => [...list].sort((a, b) => a.index - b.index).map(entry => entry.bullets.map(bullet => bullet.text))

function save() {
  emit('save', {
    headline: draft.headline,
    summary: draft.summary,
    skills: draft.skills.split(',').map(skill => skill.trim()).filter(Boolean),
    experience: byIndex(draft.experience),
    projects: byIndex(draft.projects),
    additional: draft.additional.split('\n').map(line => line.trim()).filter(Boolean),
    sections: sectionOrder(draft.sections),
    experience_order: draft.experience.map(entry => entry.index),
    projects_order: draft.projects.map(entry => entry.index),
    photo: draft.photo,
  })
}
</script>

<template>
  <form class="flex flex-col gap-3" :aria-label="t.cv.editor.label" data-test="cv-editor" @submit.prevent="save">
    <p class="m-0 text-[13px] leading-snug font-medium text-muted">{{ t.cv.editor.hint }}</p>
    <div class="flex flex-col gap-3 rounded-xl border border-default p-3">
      <UFormField :label="t.cv.editor.headline">
        <UInput v-model="draft.headline" maxlength="160" class="w-full" />
      </UFormField>
      <div class="flex flex-col gap-1" data-test="photo-toggle">
        <USwitch v-model="draft.photo" :label="t.cv.editor.photo" :disabled="!hasPhoto" />
        <span class="text-[13px] leading-snug font-medium text-muted">{{ hasPhoto ? t.cv.editor.photoNote : t.cv.editor.photoMissing }}</span>
      </div>
    </div>

    <SortableList v-model="draft.sections" :item-key="name => name" :label="name => headings[name]" data-test="sections">
      <template #default="{ item: name }">
        <section class="flex flex-col gap-2" :data-section="name">
          <h3 class="m-0 text-sm font-extrabold">{{ headings[name] }}</h3>
          <UTextarea v-if="name === 'summary'" v-model="draft.summary" :aria-label="t.cv.editor.summary" :rows="4" autoresize maxlength="1200" class="w-full" />
          <template v-else-if="name === 'skills'">
            <UTextarea v-model="draft.skills" :aria-label="t.cv.editor.skills" :rows="2" autoresize class="w-full" />
            <span class="text-[13px] font-medium text-muted">{{ t.cv.editor.skillsHint }}</span>
          </template>
          <template v-else-if="name === 'additional'">
            <UTextarea v-model="draft.additional" :aria-label="t.cv.editor.additional" :rows="2" autoresize class="w-full" />
            <span class="text-[13px] font-medium text-muted">{{ t.cv.editor.additionalHint }}</span>
          </template>
          <SortableList
            v-else-if="name === 'experience' || name === 'projects'"
            v-model="draft[name]"
            :item-key="entry => entry.index"
            :label="entry => entry.title"
          >
            <template #default="{ item: entry }">
              <div class="flex flex-col gap-2">
                <h4 class="m-0 text-sm font-bold">{{ entry.title }}</h4>
                <SortableList
                  v-model="entry.bullets"
                  :item-key="bullet => bullet.id"
                  :label="bullet => t.cv.editor.bullet(entry.bullets.indexOf(bullet) + 1, entry.title)"
                >
                  <template #default="{ item: bullet, index }">
                    <div class="flex items-start gap-1">
                      <UTextarea
                        v-model="bullet.text"
                        :aria-label="t.cv.editor.bullet(index + 1, entry.title)"
                        :rows="2"
                        autoresize
                        maxlength="400"
                        class="min-w-0 flex-1"
                      />
                      <UButton
                        icon="i-lucide-x"
                        color="neutral"
                        variant="ghost"
                        :aria-label="t.cv.editor.removeBullet(index + 1, entry.title)"
                        @click="entry.bullets.splice(index, 1)"
                      />
                    </div>
                  </template>
                </SortableList>
                <UButton
                  :label="t.cv.editor.addBullet"
                  icon="i-lucide-plus"
                  color="neutral"
                  variant="ghost"
                  size="sm"
                  class="self-start"
                  @click="entry.bullets.push({ id: next++, text: '' })"
                />
              </div>
            </template>
          </SortableList>
          <template v-else>
            <p v-for="line in readOnly[name]" :key="line" class="m-0 text-sm">{{ line }}</p>
            <span class="text-[13px] font-medium text-muted">{{ t.cv.editor.asWritten }}</span>
          </template>
        </section>
      </template>
    </SortableList>

    <p v-if="error" role="alert" class="m-0 text-sm font-bold text-error">{{ error }}</p>
    <div class="flex gap-2">
      <UButton type="submit" :label="t.cv.editor.save" :loading="saving" class="justify-center" />
      <UButton :label="t.cv.editor.cancel" color="neutral" variant="outline" @click="emit('cancel')" />
    </div>
  </form>
</template>
