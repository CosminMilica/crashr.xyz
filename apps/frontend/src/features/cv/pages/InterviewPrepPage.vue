<script setup lang="ts">
import { computed, ref } from 'vue'
import { saveFile } from '@/features/common/download'
import AppBadge from '@/features/common/components/AppBadge.vue'
import AppButton from '@/features/common/components/AppButton.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import LoadState from '@/features/common/components/LoadState.vue'
import PageHeader from '@/features/common/components/PageHeader.vue'
import { locale, t } from '@/features/common/i18n'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import { useJobQuery } from '@/features/jobs/composables/useJobs'
import ProfileGate from '@/features/profile/components/ProfileGate.vue'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import { readyForClaude } from '@/features/profile/readiness'
import { cvApi } from '../api/cvApi'
import { INTERVIEW_LIMITS, type InterviewPrep, type InterviewPrepEdit } from '../api/cv.schema'
import { letterFailure, modelLabel } from '../authorship'
import { useCvTemplate } from '../composables/useCv'
import { useInterviewPrepMutations, useInterviewPrepQuery } from '../composables/useInterviewPrep'
import MissingFactCard from '../components/MissingFactCard.vue'

const props = defineProps<{ id: string }>()
const language = computed(() => locale.value)
const { data: job } = useJobQuery(() => props.id)
const { data: prep, isPending, isError } = useInterviewPrepQuery(() => props.id, language)
const { write, save } = useInterviewPrepMutations(() => props.id, language)
const profile = useProfileQuery()
const enough = computed(() => !profile.data.value || readyForClaude(profile.data.value))
const template = useCvTemplate()

const PARTS = ['situation', 'task', 'action', 'result'] as const
const ready = computed(() => (prep.value?.status === 'ready' ? prep.value : null))
const storyTitle = (id: string | null) => ready.value?.stories.find(story => story.id === id)?.title ?? ''
const sourcesOf = (facts: string[]) => facts.map(id => ready.value?.sources[id]).filter((text): text is string => Boolean(text))
const footer = computed(() => {
  const words = t.value.cv.interview
  const current = ready.value
  if (!current) return ''
  return [words.writtenBy(current.model ? modelLabel(current.model) : ''), current.refused ? words.refused(current.refused) : '', current.edited_at ? words.edited : '']
    .filter(Boolean).join(' ')
})

const editing = ref(false)
const draft = ref<InterviewPrepEdit>({ questions: [], stories: [], ask: [] })
const editFailed = ref(false)
function startEditing(current: InterviewPrep) {
  draft.value = {
    questions: current.questions.map(({ id, text, why }) => ({ id, text, why })),
    stories: current.stories.map(({ id, title, situation, task, action, result }) => ({ id, title, situation, task, action, result })),
    ask: [...current.ask],
  }
  editFailed.value = false
  editing.value = true
}
function saveEdits(id: string) {
  editFailed.value = false
  save.mutate({ id, edit: draft.value }, {
    onSuccess: () => { editing.value = false },
    onError: () => { editFailed.value = true },
  })
}

const confirming = ref(false)
function writeAgain() {
  if (ready.value?.edited_at && !confirming.value) {
    confirming.value = true
    return
  }
  confirming.value = false
  editing.value = false
  write.mutate()
}

const downloading = ref(false)
const downloadFailed = ref(false)
async function download(id: string, format: 'pdf' | 'docx') {
  downloading.value = true
  downloadFailed.value = false
  try {
    saveFile(await cvApi.interviewPrepFile(id, format, template.value))
  }
  catch {
    downloadFailed.value = true
  }
  finally {
    downloading.value = false
  }
}
</script>

<template>
  <div class="flex w-full flex-col gap-5">
    <PageHeader :title="t.cv.interview.title" :subtitle="job ? [job.title, job.company].filter(Boolean).join(' · ') : undefined" :back="{ name: 'crashr-applications' }" />

    <LoadState :loading="isPending" :error="isError" :error-title="t.cv.interview.fileFailed">
      <section v-if="prep?.status === 'writing'" class="flex flex-col gap-2" data-test="interview-writing">
        <p class="m-0 text-sm font-semibold">{{ t.cv.interview.writing }}</p>
        <USkeleton class="h-3 w-full" />
        <USkeleton class="h-3 w-11/12" />
        <USkeleton class="h-3 w-4/5" />
      </section>

      <template v-else-if="ready">
        <div class="flex flex-wrap items-center gap-2" data-test="interview-actions">
          <template v-if="editing">
            <AppButton :label="t.cv.interview.save" kind="primary" :loading="save.isPending.value" @click="saveEdits(ready.id!)" />
            <AppButton :label="t.cv.interview.cancel" kind="ghost" @click="editing = false" />
          </template>
          <template v-else>
            <AppButton :label="t.cv.interview.edit" icon="i-lucide-pencil" @click="startEditing(ready)" />
            <AppButton :label="t.cv.interview.downloadPdf" :aria-label="t.cv.interview.downloadPdfLabel" kind="primary" :loading="downloading" @click="download(ready.id!, 'pdf')" />
            <AppButton label="DOCX" :aria-label="t.cv.interview.downloadDocxLabel" :disabled="downloading" @click="download(ready.id!, 'docx')" />
            <AppButton :label="t.cv.interview.writeAgain" kind="ghost" class="ms-auto" :loading="write.isPending.value" @click="writeAgain" />
          </template>
        </div>
        <AppCard v-if="confirming" role="alert" tone="muted" border="none" padding="sm" class="flex flex-wrap items-center gap-2 text-sm font-semibold">
          <span>{{ t.cv.interview.replaceEdits }}</span>
          <AppButton :label="t.cv.interview.confirmReplace" size="sm" kind="danger-solid" @click="writeAgain" />
          <AppButton :label="t.cv.interview.cancel" size="sm" kind="ghost" @click="confirming = false" />
        </AppCard>
        <p v-if="downloadFailed" role="alert" class="m-0 text-[13px] font-medium text-error">{{ t.cv.interview.fileFailed }}</p>
        <p v-if="editFailed" role="alert" class="m-0 text-[13px] font-medium text-error">{{ t.cv.interview.saveEditFailed }}</p>

        <section class="flex flex-col gap-3" data-test="interview-questions">
          <SectionLabel as="h2">{{ t.cv.interview.questions }}</SectionLabel>
          <template v-if="editing">
            <AppCard v-for="(question, index) in draft.questions" :key="question.id" padding="sm" class="flex flex-col gap-2">
              <UInput v-model="question.text" :aria-label="t.cv.interview.question(index + 1)" :maxlength="INTERVIEW_LIMITS.question" class="w-full" />
              <UTextarea v-model="question.why" :aria-label="t.cv.interview.why" :maxlength="INTERVIEW_LIMITS.why" autoresize :rows="2" class="w-full" />
              <AppButton :label="t.cv.interview.remove" kind="link" size="xs" class="self-start" @click="draft.questions.splice(index, 1)" />
            </AppCard>
          </template>
          <ol v-else class="m-0 flex list-none flex-col gap-2.5 p-0">
            <AppCard v-for="question in ready.questions" :key="question.id" as="li" padding="sm" class="flex flex-col gap-1" data-test="interview-question">
              <AppBadge :label="t.cv.interview.kinds[question.kind]" class="self-start" />
              <p class="m-0 text-[15px] font-bold">{{ question.text }}</p>
              <p v-if="question.why" class="m-0 text-[13px] font-medium text-muted">{{ question.why }}</p>
              <a v-if="question.story && storyTitle(question.story)" :href="`#story-${question.story}`" class="self-start text-[13px] font-bold text-crashr-400 hover:underline">
                {{ t.cv.interview.answeredBy(storyTitle(question.story)) }}
              </a>
              <span v-else class="text-[13px] font-semibold text-warning">{{ t.cv.interview.noStory }}</span>
            </AppCard>
          </ol>
        </section>

        <section class="flex flex-col gap-3" data-test="interview-stories">
          <SectionLabel as="h2">{{ t.cv.interview.stories }}</SectionLabel>
          <template v-if="editing">
            <AppCard v-for="(story, index) in draft.stories" :key="story.id" padding="sm" class="flex flex-col gap-2">
              <UInput v-model="story.title" :aria-label="t.cv.interview.storyTitle" :maxlength="INTERVIEW_LIMITS.title" class="w-full" />
              <UFormField v-for="part in PARTS" :key="part" :label="t.cv.interview.star[part]">
                <UTextarea v-model="story[part]" :maxlength="INTERVIEW_LIMITS.part" autoresize :rows="2" class="w-full" />
              </UFormField>
              <AppButton :label="t.cv.interview.remove" kind="link" size="xs" class="self-start" @click="draft.stories.splice(index, 1)" />
            </AppCard>
          </template>
          <template v-else>
            <AppCard v-for="story in ready.stories" :id="`story-${story.id}`" :key="story.id" as="article" padding="sm" class="flex flex-col gap-2" data-test="interview-story">
              <h3 class="m-0 text-base font-extrabold">{{ story.title }}</h3>
              <p v-if="story.from" class="m-0 text-xs font-bold text-muted">{{ t.cv.interview.from(story.from) }}</p>
              <dl class="m-0 flex flex-col gap-1.5">
                <div v-for="part in PARTS" :key="part" class="flex flex-col gap-0.5">
                  <SectionLabel as="dt">{{ t.cv.interview.star[part] }}</SectionLabel>
                  <dd class="m-0 text-sm leading-relaxed font-medium">{{ story[part] }}</dd>
                </div>
              </dl>
              <details v-if="sourcesOf(story.facts).length" class="text-xs" data-test="story-sources">
                <summary class="cursor-pointer font-bold text-muted">{{ t.cv.interview.sources }}</summary>
                <ul class="mt-1.5 flex flex-col gap-1 ps-4">
                  <li v-for="source in sourcesOf(story.facts)" :key="source" class="font-medium text-toned">{{ source }}</li>
                </ul>
              </details>
            </AppCard>
          </template>
        </section>

        <section class="flex flex-col gap-3" data-test="interview-ask">
          <SectionLabel as="h2">{{ t.cv.interview.ask }}</SectionLabel>
          <template v-if="editing">
            <div v-for="(_, index) in draft.ask" :key="index" class="flex items-center gap-2">
              <UInput v-model="draft.ask[index]" :aria-label="t.cv.interview.askLabel(index + 1)" :maxlength="INTERVIEW_LIMITS.ask" class="w-full" />
              <AppButton :label="t.cv.interview.remove" kind="link" size="xs" @click="draft.ask.splice(index, 1)" />
            </div>
          </template>
          <ul v-else class="m-0 flex flex-col gap-1.5 ps-5">
            <li v-for="item in ready.ask" :key="item" class="text-sm font-medium">{{ item }}</li>
          </ul>
        </section>

        <section v-if="ready.missing.length && profile.data.value" class="flex flex-col gap-3" data-test="interview-missing">
          <SectionLabel as="h2">{{ t.cv.interview.missing }}</SectionLabel>
          <p class="m-0 text-sm font-medium text-muted">{{ t.cv.interview.missingIntro }}</p>
          <MissingFactCard v-for="item in ready.missing" :key="item.question" :question="item.question" :hint="item.hint" :about="item.about" :profile="profile.data.value" />
        </section>

        <p class="m-0 text-xs font-medium text-dimmed" data-test="interview-footer">{{ footer }}</p>
      </template>

      <template v-else>
        <p v-if="prep?.status === 'failed'" class="m-0 text-sm font-medium text-muted" data-test="interview-failed">{{ letterFailure(prep, t.cv.authorship.interviewOff) }}</p>
        <p v-else class="m-0 text-sm leading-snug font-medium text-muted">{{ t.cv.interview.intro }}</p>
        <ProfileGate v-if="!enough && profile.data.value" :profile="profile.data.value" />
        <AppButton
          v-else
          :label="prep?.status === 'failed' ? t.common.actions.retry : t.cv.interview.write"
          kind="primary"
          :loading="write.isPending.value"
          size="lg"
          class="self-start"
          data-test="interview-write"
          @click="write.mutate()"
        />
      </template>
    </LoadState>
  </div>
</template>
