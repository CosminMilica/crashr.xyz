<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { t } from '@/features/common/i18n'
import type { CvDocument, EntryEdit, ProfileEntries, TailoredEdit } from '../api/cv.schema'
import { contactOf, linesOf, type CvContact } from '../contact'
import { HEADINGS, sectionOrder, type CvSection } from '../language'
import { useCvTemplate } from '../composables/useCv'
import CvPaper from './CvPaper.vue'
import SortableList from './SortableList.vue'
import TemplatePicker from './TemplatePicker.vue'

const props = withDefaults(defineProps<{
  document: CvDocument
  subtitle?: string
  hasPhoto?: boolean
  photo?: string | null
  saving?: boolean
  error?: string
  /** The roles, projects and education of the person's current profile; null when they could not be read. */
  entries?: ProfileEntries | null
  /** The person's About text in their profile. */
  about?: string
  /** The contact and links of the person's current profile. */
  profileContact?: CvContact | null
}>(), { subtitle: '', photo: null, error: '', entries: null, about: '', profileContact: null })
const emit = defineEmits<{ save: [edit: TailoredEdit], cancel: [] }>()

const MAX_SUMMARY = 1200
const profile: ProfileEntries = props.entries ?? { experience: [], projects: [], education: [] }
const shown: Record<CvSection, boolean> = {
  summary: true,
  skills: true,
  experience: props.document.experience.length > 0 || profile.experience.length > 0,
  projects: props.document.projects.length > 0 || profile.projects.length > 0,
  education: props.document.education.length > 0 || profile.education.length > 0,
  certifications: props.document.certifications.length > 0,
  languages: Boolean(props.document.languages),
  additional: true,
}
const headings = HEADINGS[props.document.language]

let next = 0
type From = { cv: number } | { profile: string }
interface Bullet { id: number, text: string }
interface Entry { key: string, from: From, title: string, meta: string, open: boolean, bullets: Bullet[] }
interface Line { key: string, from: From, degree: string, meta: string }
type ListName = 'experience' | 'projects'

const bulletsOf = (texts: string[]) => texts.map(text => ({ id: next++, text }))
const fromCv = (list: { meta: string, bullets: string[] }[], title: (index: number) => string): Entry[] =>
  list.map((entry, index) => ({ key: `cv-${index}`, from: { cv: index }, title: title(index), meta: entry.meta, open: index === 0, bullets: bulletsOf(entry.bullets) }))

const draft = reactive({
  headline: props.document.headline,
  summary: props.document.summary,
  skills: [...props.document.skills],
  additional: props.document.additional.join('\n'),
  photo: props.document.photo && props.hasPhoto,
  contact: contactOf(props.document.contact, props.document.links),
  sections: sectionOrder(props.document.sections ?? []).filter(name => shown[name]),
  experience: fromCv(props.document.experience, index => props.document.experience[index]!.role),
  projects: fromCv(props.document.projects, index => props.document.projects[index]!.name),
  education: props.document.education.map((line, index): Line => ({ key: `cv-${index}`, from: { cv: index }, degree: line.degree, meta: line.meta })),
})

const readOnly: Partial<Record<CvSection, string[]>> = {
  certifications: props.document.certifications,
  languages: props.document.languages ? [props.document.languages] : [],
}

/** The profile's entries a section can still take: none already in it, from the profile or as the CV wrote it. */
const addable = computed(() => ({
  experience: profile.experience
    .filter(item => !draft.experience.some(entry => same(entry.from, item.id) || (entry.title === item.role && entry.meta === item.meta)))
    .map(item => ({ id: item.id, title: item.role, meta: item.meta, bullets: item.bullets })),
  projects: profile.projects
    .filter(item => !draft.projects.some(entry => same(entry.from, item.id) || (entry.title === item.name && entry.meta === item.meta)))
    .map(item => ({ id: item.id, title: item.name, meta: item.meta, bullets: item.bullets })),
  education: profile.education
    .filter(item => !draft.education.some(line => same(line.from, item.id) || (line.degree === item.degree && line.meta === item.meta)))
    .map(item => ({ id: item.id, title: item.degree, meta: item.meta, bullets: [] as string[] })),
}))
const same = (from: From, id: string) => 'profile' in from && from.profile === id

function add(section: ListName | 'education', id: string) {
  const item = addable.value[section].find(candidate => candidate.id === id)
  if (!item) return
  if (section === 'education') draft.education.push({ key: `profile-${id}`, from: { profile: id }, degree: item.title, meta: item.meta })
  else draft[section].push({ key: `profile-${id}`, from: { profile: id }, title: item.title, meta: item.meta, open: true, bullets: bulletsOf(item.bullets) })
}
const addMenu = (section: ListName | 'education') => [addable.value[section].map(item => ({
  label: item.title,
  description: item.meta,
  onSelect: () => add(section, item.id),
}))]

const newSkill = ref('')
function addSkills() {
  for (const skill of newSkill.value.split(',').map(item => item.trim())) {
    if (skill && !draft.skills.some(known => known.toLowerCase() === skill.toLowerCase())) draft.skills.push(skill)
  }
  newSkill.value = ''
}

const lines = (text: string) => text.split('\n').map(line => line.trim()).filter(Boolean)
const texts = (entry: Entry) => entry.bullets.map(bullet => bullet.text)
const entryEdit = (entry: Entry): EntryEdit => ({ ...entry.from, bullets: texts(entry) })

const edit = (): TailoredEdit => ({
  headline: draft.headline,
  summary: draft.summary,
  skills: [...draft.skills],
  additional: lines(draft.additional),
  sections: sectionOrder(draft.sections),
  experience_entries: draft.experience.map(entryEdit),
  project_entries: draft.projects.map(entryEdit),
  education_entries: draft.education.map(line => ({ ...line.from })),
  photo: draft.photo,
  ...linesOf(draft.contact),
})
const saved = JSON.stringify(edit())
const dirty = computed(() => newSkill.value.trim() !== '' || JSON.stringify(edit()) !== saved)

/** The CV as it will look once saved, for the live preview. */
const preview = computed<CvDocument>(() => ({
  ...props.document,
  headline: draft.headline,
  summary: draft.summary,
  skills: draft.skills,
  additional: lines(draft.additional),
  sections: [...draft.sections],
  photo: draft.photo,
  ...linesOf(draft.contact),
  experience: draft.experience.map(entry => ({ role: entry.title, meta: entry.meta, bullets: texts(entry).filter(text => text.trim()) })),
  projects: draft.projects.map(entry => ({ name: entry.title, meta: entry.meta, bullets: texts(entry).filter(text => text.trim()) })),
  education: draft.education.map(line => ({ degree: line.degree, meta: line.meta })),
}))

const about = computed(() => props.about.trim())
const CONTACT_FIELDS = ['email', 'phone', 'place', 'github', 'linkedin', 'website'] as const
const profileContactDiffers = computed(() => props.profileContact !== null
  && JSON.stringify(linesOf(props.profileContact)) !== JSON.stringify(linesOf(draft.contact)))
function useProfileContact() {
  if (props.profileContact) Object.assign(draft.contact, props.profileContact)
}
const initials = props.document.name.split(/\s+/).filter(Boolean).slice(0, 2).map(word => word[0]!.toUpperCase()).join('')
const view = ref<'edit' | 'preview'>('edit')
const template = useCvTemplate()

function save() {
  addSkills()
  emit('save', edit())
}
</script>

<template>
  <form class="flex flex-col" :aria-label="t.cv.editor.label" data-test="cv-editor" @submit.prevent="save">
    <header class="sticky top-0 z-20 -mx-4 -mt-4 mb-6 flex flex-wrap items-center gap-x-4 gap-y-3 border-b border-default bg-default/90 px-4 py-3 backdrop-blur sm:-mx-8 sm:px-8 min-[900px]:-mx-12 min-[900px]:-mt-8 min-[900px]:px-12">
      <div class="flex min-w-0 flex-1 items-center gap-3">
        <UButton :label="t.cv.editor.back" icon="i-lucide-chevron-left" variant="ghost" color="neutral" class="shrink-0 px-1 text-toned" @click="emit('cancel')" />
        <span class="h-6 w-px shrink-0 bg-accented max-sm:hidden" aria-hidden="true" />
        <div class="flex min-w-0 flex-col">
          <h1 class="m-0 truncate text-[17px] leading-tight font-extrabold tracking-tight">{{ t.cv.editor.title }}</h1>
          <p v-if="subtitle" class="m-0 truncate text-[13px] font-semibold text-muted">{{ subtitle }}</p>
        </div>
      </div>
      <div class="flex items-center gap-2 max-sm:w-full">
        <span v-if="dirty" class="mr-1 flex items-center gap-2 text-[13px] font-bold text-muted max-sm:flex-1" data-test="unsaved">
          <span class="size-2 rounded-full bg-ember-400" aria-hidden="true" />{{ t.cv.editor.unsaved }}
        </span>
        <UButton :label="t.cv.editor.cancel" color="neutral" variant="outline" class="max-sm:ml-auto" @click="emit('cancel')" />
        <UButton type="submit" :label="t.cv.editor.save" :loading="saving" class="px-5" />
      </div>
    </header>

    <p v-if="error" role="alert" class="m-0 mb-4 text-sm font-bold text-error">{{ error }}</p>

    <div role="group" :aria-label="t.cv.editor.view" class="mb-5 flex gap-1 rounded-[10px] bg-accented p-1 min-[1200px]:hidden">
      <UButton
        v-for="option in [{ id: 'edit', label: t.cv.editor.editTab }, { id: 'preview', label: t.cv.editor.previewTab }] as const"
        :key="option.id"
        :label="option.label"
        :aria-pressed="view === option.id"
        color="neutral"
        :variant="view === option.id ? 'soft' : 'ghost'"
        class="flex-1 justify-center"
        :class="view === option.id ? 'bg-ink-700' : ''"
        @click="view = option.id"
      />
    </div>

    <div class="grid items-start gap-10 min-[1200px]:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
      <div class="flex flex-col gap-6" :class="view === 'preview' ? 'max-[1199px]:hidden' : ''">
        <p class="m-0 px-4 text-[13px] leading-snug font-medium text-dimmed">{{ t.cv.editor.hint }}</p>
        <p v-if="entries === null" role="status" class="m-0 px-4 text-[13px] font-bold text-warning">{{ t.cv.editor.entriesFailed }}</p>

        <div class="flex flex-col gap-2 px-4">
          <div class="flex items-end gap-4">
            <div class="flex size-14 shrink-0 items-center justify-center overflow-hidden rounded-[10px] bg-accented text-lg font-extrabold text-toned">
              <img v-if="photo && hasPhoto" :src="photo" alt="" class="size-full object-cover">
              <span v-else aria-hidden="true">{{ initials }}</span>
            </div>
            <UFormField :label="t.cv.editor.headline" class="min-w-0 flex-1" :ui="{ label: 'text-[11px] font-extrabold uppercase tracking-[0.08em] text-dimmed' }">
              <UInput v-model="draft.headline" variant="soft" size="lg" maxlength="160" class="w-full" :ui="{ base: 'font-bold' }" />
            </UFormField>
          </div>
          <div class="flex flex-col gap-1" data-test="photo-toggle">
            <USwitch v-model="draft.photo" :label="t.cv.editor.photo" :disabled="!hasPhoto" />
            <span class="text-xs leading-snug font-medium text-dimmed">{{ hasPhoto ? t.cv.editor.photoNote : t.cv.editor.photoMissing }}</span>
          </div>
          <fieldset class="m-0 mt-2 flex flex-col gap-2 border-0 p-0" data-test="contact">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <legend class="float-left p-0 text-[11px] font-extrabold tracking-[0.08em] text-dimmed uppercase">{{ t.cv.editor.contact }}</legend>
              <UButton
                v-if="profileContactDiffers"
                :label="t.cv.editor.useProfileContact"
                icon="i-lucide-user-round"
                variant="ghost"
                size="xs"
                class="font-extrabold"
                @click="useProfileContact"
              />
            </div>
            <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <UInput
                v-for="field in CONTACT_FIELDS"
                :key="field"
                v-model="draft.contact[field]"
                :aria-label="t.cv.editor.contactFields[field]"
                :placeholder="t.cv.editor.contactFields[field]"
                :type="field === 'email' ? 'email' : field === 'phone' ? 'tel' : 'text'"
                variant="soft"
                maxlength="200"
                class="w-full"
              />
            </div>
            <span class="text-xs leading-snug font-medium text-dimmed">{{ t.cv.editor.contactHint }}</span>
          </fieldset>
        </div>

        <SortableList v-model="draft.sections" :item-key="name => name" :label="name => headings[name]" data-test="sections">
          <template #default="{ item: name }">
            <section class="flex flex-col gap-2.5" :data-section="name">
              <div class="flex items-center justify-between gap-3">
                <h2 class="m-0 text-[11px] font-extrabold tracking-[0.08em] text-dimmed uppercase">{{ headings[name] }}</h2>
                <div v-if="name === 'summary'" class="flex items-center gap-2">
                  <UButton
                    v-if="about && about !== draft.summary.trim()"
                    :label="t.cv.editor.useAbout"
                    icon="i-lucide-user-round"
                    variant="ghost"
                    size="xs"
                    class="font-extrabold"
                    @click="draft.summary = about"
                  />
                  <span class="text-xs font-bold text-dimmed tabular-nums">{{ t.cv.editor.characters(draft.summary.length, MAX_SUMMARY) }}</span>
                </div>
                <span v-if="readOnly[name]" class="flex items-center gap-1 text-xs font-bold text-dimmed">
                  <UIcon name="i-lucide-lock" class="size-3" />{{ t.cv.editor.asWritten }}
                </span>
              </div>

              <template v-if="name === 'summary'">
                <UTextarea
                  v-model="draft.summary"
                  :aria-label="t.cv.editor.summary"
                  variant="soft"
                  :rows="3"
                  autoresize
                  :maxlength="MAX_SUMMARY"
                  class="w-full"
                  :ui="{ base: 'text-[15px] leading-relaxed' }"
                  data-test="summary"
                />
              </template>

              <template v-else-if="name === 'skills'">
                <div class="flex flex-wrap items-center gap-2">
                  <span v-for="(skill, at) in draft.skills" :key="skill" class="flex h-[30px] items-center gap-1 rounded-full bg-accented pr-1 pl-3 text-[13px] font-bold">
                    {{ skill }}
                    <button
                      type="button"
                      class="flex size-5 items-center justify-center rounded-full text-dimmed hover:bg-ink-700 hover:text-default"
                      :aria-label="t.cv.editor.removeSkill(skill)"
                      @click="draft.skills.splice(at, 1)"
                    >
                      <UIcon name="i-lucide-x" class="size-3" />
                    </button>
                  </span>
                  <input
                    v-model="newSkill"
                    :aria-label="t.cv.editor.addSkill"
                    :placeholder="`+ ${t.cv.editor.addSkill}`"
                    class="h-[30px] w-44 rounded-full border border-dashed border-accented bg-transparent px-3 text-[13px] font-bold text-default placeholder:text-primary focus:border-primary focus:outline-none focus:placeholder:text-dimmed"
                    @keydown.enter.prevent="addSkills"
                    @blur="addSkills"
                  >
                </div>
                <span class="text-xs font-medium text-dimmed">{{ t.cv.editor.skillsHint }}</span>
              </template>

              <template v-else-if="name === 'additional'">
                <UTextarea
                  v-model="draft.additional"
                  :aria-label="t.cv.editor.additional"
                  variant="ghost"
                  :rows="2"
                  autoresize
                  class="-mx-3 w-[calc(100%+1.5rem)]"
                  :ui="{ base: 'text-sm leading-relaxed' }"
                />
                <span class="text-xs font-medium text-dimmed">{{ t.cv.editor.additionalHint }}</span>
              </template>

              <template v-else-if="name === 'experience' || name === 'projects'">
                <p v-if="!draft[name].length" class="m-0 text-sm font-medium text-dimmed">{{ t.cv.editor.noEntries }}</p>
                <SortableList
                  v-model="draft[name]"
                  variant="entry"
                  :item-key="entry => entry.key"
                  :label="entry => entry.title"
                >
                  <template #default="{ item: entry }">
                    <div class="flex flex-col gap-1.5">
                      <div class="flex min-w-0 items-center gap-1">
                        <h3 class="m-0 min-w-0 flex-1">
                          <button type="button" class="flex min-h-7 w-full min-w-0 items-center gap-2 text-left" :aria-expanded="entry.open" @click="entry.open = !entry.open">
                            <UIcon name="i-lucide-chevron-right" class="size-3.5 shrink-0 text-dimmed transition-transform" :class="entry.open ? 'rotate-90' : ''" />
                            <span class="shrink-0 text-[15px] font-extrabold">{{ entry.title }}</span>
                            <UBadge v-if="'profile' in entry.from" :label="t.cv.editor.fromProfile" color="primary" variant="soft" size="sm" class="shrink-0" />
                            <span class="truncate text-[13px] font-semibold text-dimmed">{{ [entry.meta, entry.open ? '' : t.cv.editor.bullets(entry.bullets.length)].filter(Boolean).join(' · ') }}</span>
                          </button>
                        </h3>
                        <UButton
                          icon="i-lucide-x"
                          color="neutral"
                          variant="ghost"
                          size="sm"
                          :aria-label="t.cv.editor.removeEntry(entry.title)"
                          @click="draft[name].splice(draft[name].indexOf(entry), 1)"
                        />
                      </div>
                      <div v-show="entry.open" class="ml-1.5 flex flex-col gap-1 border-l-2 border-default pl-3">
                        <SortableList
                          v-model="entry.bullets"
                          variant="bullet"
                          :item-key="bullet => bullet.id"
                          :label="bullet => t.cv.editor.bullet(entry.bullets.indexOf(bullet) + 1, entry.title)"
                        >
                          <template #default="{ item: bullet, index }">
                            <div class="flex items-start gap-1">
                              <UTextarea
                                v-model="bullet.text"
                                :aria-label="t.cv.editor.bullet(index + 1, entry.title)"
                                variant="none"
                                :rows="1"
                                autoresize
                                maxlength="400"
                                class="min-w-0 flex-1"
                                :ui="{ base: 'px-2 py-1.5 text-sm leading-relaxed' }"
                              />
                              <UButton
                                icon="i-lucide-x"
                                color="neutral"
                                variant="ghost"
                                size="sm"
                                class="mt-0.5 opacity-0 group-focus-within:opacity-100 group-hover:opacity-100 focus-visible:opacity-100"
                                :aria-label="t.cv.editor.removeBullet(index + 1, entry.title)"
                                @click="entry.bullets.splice(index, 1)"
                              />
                            </div>
                          </template>
                        </SortableList>
                        <UButton
                          :label="t.cv.editor.addBullet"
                          icon="i-lucide-plus"
                          variant="ghost"
                          size="sm"
                          class="self-start font-extrabold"
                          @click="entry.bullets.push({ id: next++, text: '' })"
                        />
                      </div>
                    </div>
                  </template>
                </SortableList>
                <UDropdownMenu v-if="addable[name].length" :items="addMenu(name)" :content="{ align: 'start' }" :ui="{ content: 'max-w-[min(32rem,90vw)]', itemDescription: 'truncate' }">
                  <UButton :label="t.cv.editor.addFromProfile" icon="i-lucide-plus" variant="ghost" size="sm" class="self-start font-extrabold" :data-test="`add-${name}`" />
                </UDropdownMenu>
              </template>

              <template v-else-if="name === 'education'">
                <p v-if="!draft.education.length" class="m-0 text-sm font-medium text-dimmed">{{ t.cv.editor.noEntries }}</p>
                <SortableList v-model="draft.education" variant="entry" :item-key="line => line.key" :label="line => line.degree">
                  <template #default="{ item: line, index }">
                    <div class="flex items-start gap-1">
                      <p class="m-0 min-w-0 flex-1 text-sm text-toned">
                        {{ [line.degree, line.meta].filter(Boolean).join(' · ') }}
                        <UBadge v-if="'profile' in line.from" :label="t.cv.editor.fromProfile" color="primary" variant="soft" size="sm" class="ms-1 align-middle" />
                      </p>
                      <UButton icon="i-lucide-x" color="neutral" variant="ghost" size="sm" :aria-label="t.cv.editor.removeEntry(line.degree)" @click="draft.education.splice(index, 1)" />
                    </div>
                  </template>
                </SortableList>
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <UDropdownMenu v-if="addable.education.length" :items="addMenu('education')" :content="{ align: 'start' }" :ui="{ content: 'max-w-[min(32rem,90vw)]', itemDescription: 'truncate' }">
                    <UButton :label="t.cv.editor.addFromProfile" icon="i-lucide-plus" variant="ghost" size="sm" class="self-start font-extrabold" data-test="add-education" />
                  </UDropdownMenu>
                  <span class="text-xs font-medium text-dimmed">{{ t.cv.editor.educationHint }}</span>
                </div>
              </template>

              <template v-else>
                <p v-for="line in readOnly[name]" :key="line" class="m-0 text-sm text-toned">{{ line }}</p>
              </template>
            </section>
          </template>
        </SortableList>

        <p class="m-0 px-4 text-xs font-medium text-dimmed">{{ t.cv.editor.moveHint }}</p>
      </div>

      <aside
        class="flex flex-col gap-3 min-[1200px]:sticky min-[1200px]:top-24"
        :class="view === 'edit' ? 'max-[1199px]:hidden' : ''"
        :aria-label="t.cv.editor.preview"
      >
        <div class="flex flex-wrap items-center justify-between gap-3">
          <span class="text-[11px] font-extrabold tracking-[0.08em] text-dimmed uppercase">{{ t.cv.editor.preview }}</span>
          <TemplatePicker v-model="template" size="sm" />
        </div>
        <CvPaper :document="preview" :template="template" :photo="photo" :highlights="[]" />
      </aside>
    </div>
  </form>
</template>
