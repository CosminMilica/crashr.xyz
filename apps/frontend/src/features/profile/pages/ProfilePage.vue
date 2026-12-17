<script setup lang="ts">
import { computed, reactive } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import LoadState from '@/features/common/components/LoadState.vue'
import PageHeader from '@/features/common/components/PageHeader.vue'
import { t } from '@/features/common/i18n'
import { useProfileQuery } from '../composables/useProfile'
import AboutFields from '../components/AboutFields.vue'
import AdditionalInfoEditor from '../components/AdditionalInfoEditor.vue'
import CertificationsEditor from '../components/CertificationsEditor.vue'
import ContactFields from '../components/ContactFields.vue'
import CvImport from '../components/CvImport.vue'
import CvNotesEditor from '../components/CvNotesEditor.vue'
import EducationEditor from '../components/EducationEditor.vue'
import ExperienceEditor from '../components/ExperienceEditor.vue'
import LanguagesEditor from '../components/LanguagesEditor.vue'
import PreferencesFields from '../components/PreferencesFields.vue'
import ProfileSection from '../components/ProfileSection.vue'
import ProjectsEditor from '../components/ProjectsEditor.vue'
import ReadinessCard from '../components/ReadinessCard.vue'
import ProfileProbeCard from '@/features/cv/components/ProfileProbeCard.vue'
import SkillsEditor from '../components/SkillsEditor.vue'

const { data: profile, isPending, isError, refetch } = useProfileQuery()
const open = reactive({
  about: false, contact: false, preferences: false, skills: false, additional: false, notes: false,
  experience: false, projects: false, education: false, certifications: false, languages: false,
})

const summaries = computed(() => {
  const p = profile.value
  if (!p) return null
  const filled = (value: string) => value.trim().length > 0
  const words = t.value.profile.page
  return {
    about: filled(p.about) && filled(p.headline) ? words.done : words.toDo,
    contact: `${[p.email, p.phone, p.github, p.linkedin, p.city, p.country].filter(filled).length}/6`,
    preferences: p.work_modes.length || filled(p.work_authorization) || p.target_roles.length ? words.set : words.toDo,
    projects: words.projects(p.projects.length),
    certifications: words.certifications(p.certifications.length),
    additional: words.lines(p.additional_info.length),
    notes: words.notes([...p.experience, ...p.projects, p].reduce((sum, entry) => sum + entry.notes.length, 0)),
    skills: words.skills(p.skills.length),
    experience: words.roles(p.experience.length),
    education: words.degrees(p.education.length),
    languages: words.languages(p.languages.length),
  }
})
</script>

<template>
  <div class="flex w-full flex-col gap-3.5">
    <PageHeader :title="t.profile.details.title" :subtitle="t.profile.details.subtitle" :back="{ name: 'crashr-profile' }" :back-label="t.profile.details.back">
      <template v-if="profile" #actions>
        <CvImport :profile="profile" />
      </template>
    </PageHeader>
    <LoadState
      :loading="isPending"
      :error="isError || !profile"
      :error-title="t.profile.page.loadError"
      :error-description="t.profile.page.loadErrorHint"
      :retry-label="t.common.actions.retry"
      @retry="refetch()"
    >
      <template #loading>
        <div class="flex flex-col gap-3" aria-busy="true">
          <USkeleton class="h-40 w-full rounded-[14px]" />
          <USkeleton class="h-13 w-full" />
          <USkeleton class="h-13 w-full" />
        </div>
      </template>
      <template v-if="summaries && profile">
        <ReadinessCard :profile="profile" heading="h2" />
        <ProfileProbeCard :profile="profile" />
        <div class="flex flex-col gap-3.5 min-[900px]:grid min-[900px]:grid-cols-2 min-[900px]:items-start min-[900px]:gap-x-12">
          <div class="flex flex-col">
            <ProfileSection v-model:open="open.about" :title="t.profile.page.sections.about" icon="i-lucide-pencil" :summary="summaries.about">
              <AboutFields :profile="profile" />
            </ProfileSection>
            <ProfileSection v-model:open="open.contact" :title="t.profile.page.sections.contact" icon="i-lucide-contact" :summary="summaries.contact">
              <ContactFields :profile="profile" />
            </ProfileSection>
            <ProfileSection v-model:open="open.preferences" :title="t.profile.page.sections.preferences" icon="i-lucide-sliders-horizontal" :summary="summaries.preferences">
              <PreferencesFields :profile="profile" />
            </ProfileSection>
            <ProfileSection v-model:open="open.skills" :title="t.profile.page.sections.skills" icon="i-lucide-sparkle" :summary="summaries.skills">
              <SkillsEditor :profile="profile" />
            </ProfileSection>
            <ProfileSection v-model:open="open.additional" :title="t.profile.page.sections.additional" icon="i-lucide-list-plus" :summary="summaries.additional">
              <AdditionalInfoEditor :profile="profile" />
            </ProfileSection>
            <ProfileSection v-model:open="open.notes" :title="t.profile.page.sections.notes" icon="i-lucide-notebook-pen" :summary="summaries.notes">
              <CvNotesEditor :profile="profile" />
            </ProfileSection>
          </div>
          <div class="flex flex-col">
            <ProfileSection v-model:open="open.experience" :title="t.profile.page.sections.experience" icon="i-lucide-briefcase" :summary="summaries.experience">
              <ExperienceEditor :profile="profile" />
            </ProfileSection>
            <ProfileSection v-model:open="open.projects" :title="t.profile.page.sections.projects" icon="i-lucide-folder-git-2" :summary="summaries.projects">
              <ProjectsEditor :profile="profile" />
            </ProfileSection>
            <ProfileSection v-model:open="open.education" :title="t.profile.page.sections.education" icon="i-lucide-graduation-cap" :summary="summaries.education">
              <EducationEditor :profile="profile" />
            </ProfileSection>
            <ProfileSection v-model:open="open.certifications" :title="t.profile.page.sections.certifications" icon="i-lucide-badge-check" :summary="summaries.certifications">
              <CertificationsEditor :profile="profile" />
            </ProfileSection>
            <ProfileSection v-model:open="open.languages" :title="t.profile.page.sections.languages" icon="i-lucide-globe" :summary="summaries.languages">
              <LanguagesEditor :profile="profile" />
            </ProfileSection>
          </div>
        </div>
        <AppButton kind="primary" :to="{ name: 'crashr-job-add' }" :label="t.profile.page.addJob" size="lg" block class="min-[900px]:hidden" />
      </template>
    </LoadState>
  </div>
</template>
