<script setup lang="ts">
import { computed } from 'vue'
import { t } from '@/features/common/i18n'
import { experienceInput, projectInput, type Experience, type Profile, type Project } from '../api/profile.schema'
import { useProfileMutations } from '../composables/useProfile'
import NotesList from './NotesList.vue'

/** The notes Prepare your CV saved from the person's answers, by the job or project they are about. */
const props = defineProps<{ profile: Profile }>()
const { experience, projects, patch } = useProfileMutations()

const without = <T>(list: T[], index: number) => list.filter((_, at) => at !== index)
const pending = computed(() => experience.update.isPending.value || projects.update.isPending.value || patch.isPending.value)
const total = computed(() =>
  props.profile.experience.reduce((sum, role) => sum + role.notes.length, 0)
  + props.profile.projects.reduce((sum, project) => sum + project.notes.length, 0)
  + props.profile.notes.length)

function removeRoleNote(role: Experience, index: number) {
  experience.update.mutate({ id: role.id, body: experienceInput(role, { notes: without(role.notes, index) }) })
}
function removeProjectNote(project: Project, index: number) {
  projects.update.mutate({ id: project.id, body: projectInput(project, { notes: without(project.notes, index) }) })
}
function removeNote(index: number) {
  patch.mutate({ notes: without(props.profile.notes, index) })
}
</script>

<template>
  <p class="m-0 text-[13px] leading-snug font-medium text-muted">{{ total ? t.profile.notes.about : t.profile.notes.empty }}</p>
  <NotesList
    v-for="role in profile.experience"
    :key="role.id"
    :notes="role.notes"
    :title="role.company ? `${role.role} · ${role.company}` : role.role"
    :of="role.role"
    :pending="pending"
    @remove="index => removeRoleNote(role, index)"
  />
  <NotesList
    v-for="project in profile.projects"
    :key="project.id"
    :notes="project.notes"
    :title="project.name"
    :of="project.name"
    :pending="pending"
    @remove="index => removeProjectNote(project, index)"
  />
  <NotesList :notes="profile.notes" :title="t.profile.notes.general" :of="t.profile.notes.yourNotes" :pending="pending" @remove="removeNote" />
</template>
