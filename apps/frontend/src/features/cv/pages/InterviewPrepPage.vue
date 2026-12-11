<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ROUNDS, type Round } from '@/features/applications/api/applications.schema'
import { useApplicationsQuery } from '@/features/applications/composables/useApplications'
import { saveFile } from '@/features/common/download'
import AppButton from '@/features/common/components/AppButton.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import LoadState from '@/features/common/components/LoadState.vue'
import PageHeader from '@/features/common/components/PageHeader.vue'
import SegmentedControl from '@/features/common/components/SegmentedControl.vue'
import { locale, t } from '@/features/common/i18n'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import { useJobQuery } from '@/features/jobs/composables/useJobs'
import ProfileGate from '@/features/profile/components/ProfileGate.vue'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import { readyForClaude } from '@/features/profile/readiness'
import { cvApi } from '../api/cvApi'
import { INTERVIEW_LIMITS, type InterviewPrep } from '../api/cv.schema'
import { letterFailure, modelLabel } from '../authorship'
import { useCvTemplate } from '../composables/useCv'
import { useInterviewPrepMutations, useInterviewPrepQuery, useStoryBankQuery } from '../composables/useInterviewPrep'
import ClaimSentences from '../components/ClaimSentences.vue'
import HrScreenCard from '../components/HrScreenCard.vue'
import MissingFactCard from '../components/MissingFactCard.vue'
import PrepAnswer from '../components/PrepAnswer.vue'
import TechChecklist from '../components/TechChecklist.vue'

const props = defineProps<{ id: string }>()
const route = useRoute()
const language = computed(() => locale.value)
const { data: job } = useJobQuery(() => props.id)
const profile = useProfileQuery()
const applications = useApplicationsQuery()

/** The round of the next interview scheduled for the job, else the one the link asks for, else technical. */
const nextRound = computed(() => {
  const now = Date.now()
  const interviews = applications.data.value?.find(item => item.job_id === props.id)?.interviews ?? []
  return interviews.filter(item => Date.parse(item.starts_at) >= now)
    .sort((a, b) => Date.parse(a.starts_at) - Date.parse(b.starts_at))[0]?.round ?? null
})
const picked = ref<Round | null>(null)
const round = computed<Round | null>(() => picked.value
  ?? (applications.isPending.value ? null : nextRound.value ?? ROUNDS.find(item => item === route.query.round) ?? 'technical'))
const tab = computed({ get: () => round.value ?? 'technical', set: (value: Round) => { picked.value = value } })
const tabs = computed(() => ROUNDS.map(value => ({ value, label: t.value.applications.rounds[value], test: `round-${value}` })))
const withCard = computed(() => round.value === 'hr' || round.value === 'final')

const { data: prep, isPending, isError } = useInterviewPrepQuery(() => props.id, language, round)
const { write, save, refuse } = useInterviewPrepMutations(() => props.id, language, round)
const bank = useStoryBankQuery(language)
const enough = computed(() => !profile.data.value || readyForClaude(profile.data.value))
const template = useCvTemplate()

const PARTS = ['situation', 'task', 'action', 'result'] as const
const ready = computed(() => (prep.value?.status === 'ready' ? prep.value : null))
/** A version 1 prep carries its own stories; a version 2 one maps the person's story bank. */
const ownStories = computed(() => Boolean(ready.value?.stories.length))
const storyTitle = (id: string | null) => (ownStories.value ? ready.value?.stories : bank.data.value?.stories)?.find(story => story.id === id)?.title ?? ''
const storyAt = (id: string | null) => (ownStories.value ? { hash: `#story-${id}` } : { name: 'crashr-stories', hash: `#story-${id}` })
const missingFor = (text: string) => ready.value?.missing.find(item => item.question === text)
const leftMissing = computed(() => ready.value?.missing.filter(item => !ready.value!.questions.some(question => question.text === item.question)) ?? [])
const sourcesOf = (facts: string[]) => facts.map(id => ready.value?.sources[id]).filter((text): text is string => Boolean(text))
const footer = computed(() => {
  const words = t.value.cv.interview
  const current = ready.value
  if (!current) return ''
  return [words.writtenBy(current.model ? modelLabel(current.model) : ''), current.refused ? words.refused(current.refused) : '', current.edited_at ? words.edited : '']
    .filter(Boolean).join(' ')
})

const lines = (text: string) => text.split('\n').map(line => line.trim()).filter(Boolean)
const editing = ref(false)
const draft = ref({ questions: [] as { id: string, text: string, why: string, answer: string }[], ask: [] as string[], pitch: '' })
const editFailed = ref(false)
function startEditing(current: InterviewPrep) {
  draft.value = {
    questions: current.questions.map(({ id, text, why, answer }) => ({ id, text, why, answer: answer.join('\n') })),
    ask: [...current.ask],
    pitch: current.pitch.join('\n'),
  }
  editFailed.value = false
  editing.value = true
}
/** Why the service would refuse the edits, in the person's words; '' when it keeps them. */
const editProblem = computed(() => {
  const words = t.value.cv.interview
  const overflows = (text: string, most: number) => lines(text).length > most || lines(text).some(line => line.length > INTERVIEW_LIMITS.sentence)
  const blank = draft.value.questions.findIndex(question => !question.text.trim())
  if (blank >= 0) return words.questionEmpty(blank + 1)
  const long = draft.value.questions.findIndex(question => overflows(question.answer, INTERVIEW_LIMITS.sentences))
  if (long >= 0) return words.answerTooLong(long + 1, INTERVIEW_LIMITS.sentences, INTERVIEW_LIMITS.sentence)
  if (overflows(draft.value.pitch, INTERVIEW_LIMITS.pitch)) return words.pitchTooLong(INTERVIEW_LIMITS.pitch, INTERVIEW_LIMITS.sentence)
  return ''
})
function saveEdits(id: string) {
  if (editProblem.value) return
  editFailed.value = false
  const edit = {
    questions: draft.value.questions.map(question => ({ ...question, answer: lines(question.answer) })),
    ask: draft.value.ask,
    pitch: lines(draft.value.pitch),
  }
  save.mutate({ id, edit }, {
    onSuccess: () => { editing.value = false },
    onError: () => { editFailed.value = true },
  })
}

const refuseFailed = ref(false)
function refuseSentence(text: string) {
  refuseFailed.value = false
  refuse.mutate({ text, prepId: ready.value!.id! }, { onError: () => { refuseFailed.value = true } })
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

watch([round, language], () => {
  editing.value = false
  confirming.value = false
  editFailed.value = false
  refuseFailed.value = false
})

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
    <PageHeader :title="t.cv.interview.title" :subtitle="job ? [job.title, job.company].filter(Boolean).join(' · ') : undefined" :back="{ name: 'crashr-applications' }">
      <template #actions>
        <AppButton :label="t.cv.interview.storyBank" icon="i-lucide-book-open" kind="secondary" :to="{ name: 'crashr-stories' }" data-test="interview-story-bank" />
      </template>
    </PageHeader>

    <template v-if="round">
      <div class="flex flex-col gap-2">
        <SegmentedControl v-model="tab" :options="tabs" :label="t.cv.interview.rounds" mode="tabs" />
        <p class="m-0 text-sm font-medium text-muted" data-test="interview-pack">{{ t.cv.interview.packs[round] }}</p>
      </div>

      <HrScreenCard v-if="withCard && job && profile.data.value" :job="job" :profile="profile.data.value">
        <div v-if="ready && (ready.pitch.length || editing)" class="flex flex-col gap-1" data-test="interview-pitch">
          <SectionLabel as="h3">{{ t.cv.interview.pitch }}</SectionLabel>
          <p class="m-0 text-[13px] font-medium text-muted">{{ t.cv.interview.pitchIntro }}</p>
          <UTextarea
            v-if="editing"
            v-model="draft.pitch"
            :aria-label="t.cv.interview.pitchLabel"
            :maxlength="INTERVIEW_LIMITS.sentence * INTERVIEW_LIMITS.pitch"
            autoresize
            :rows="3"
            class="w-full"
          />
          <ClaimSentences v-else :sentences="ready.pitch" :busy="refuse.isPending.value" @refuse="refuseSentence" />
        </div>
      </HrScreenCard>
      <TechChecklist v-if="round === 'technical' && job && profile.data.value" :job="job" :profile="profile.data.value" />
    </template>

    <LoadState :loading="!round || isPending" :error="isError" :error-title="t.cv.interview.fileFailed">
      <section v-if="prep?.status === 'writing'" class="flex flex-col gap-2" data-test="interview-writing">
        <p class="m-0 text-sm font-semibold">{{ t.cv.interview.writing }}</p>
        <USkeleton class="h-3 w-full" />
        <USkeleton class="h-3 w-11/12" />
        <USkeleton class="h-3 w-4/5" />
      </section>

      <template v-else-if="ready">
        <div class="flex flex-wrap items-center gap-2" data-test="interview-actions">
          <template v-if="editing">
            <AppButton :label="t.cv.interview.save" kind="primary" :loading="save.isPending.value" :disabled="Boolean(editProblem)" @click="saveEdits(ready.id!)" />
            <AppButton :label="t.cv.interview.cancel" kind="ghost" @click="editing = false" />
          </template>
          <template v-else>
            <AppButton :label="t.cv.interview.edit" icon="i-lucide-pencil" @click="startEditing(ready)" />
            <AppButton :label="t.cv.interview.downloadPdf" :aria-label="t.cv.interview.downloadPdfLabel" kind="primary" :loading="downloading" @click="download(ready.id!, 'pdf')" />
            <AppButton label="DOCX" :aria-label="t.cv.interview.downloadDocxLabel" :disabled="downloading" @click="download(ready.id!, 'docx')" />
            <AppButton
              :label="t.cv.interview.practice"
              icon="i-lucide-mic"
              kind="accent"
              :to="{ name: 'crashr-practice', params: { id: props.id }, query: { round: ready.round } }"
              data-test="interview-practice"
            />
            <AppButton :label="t.cv.interview.writeAgain" kind="ghost" class="ms-auto" :loading="write.isPending.value" @click="writeAgain" />
          </template>
        </div>
        <AppCard v-if="confirming" role="alert" tone="muted" border="none" padding="sm" class="flex flex-wrap items-center gap-2 text-sm font-semibold">
          <span>{{ t.cv.interview.replaceEdits }}</span>
          <AppButton :label="t.cv.interview.confirmReplace" size="sm" kind="danger-solid" @click="writeAgain" />
          <AppButton :label="t.cv.interview.cancel" size="sm" kind="ghost" @click="confirming = false" />
        </AppCard>
        <p v-if="downloadFailed" role="alert" class="m-0 text-[13px] font-medium text-error">{{ t.cv.interview.fileFailed }}</p>
        <p v-if="editing && editProblem" role="alert" class="m-0 text-[13px] font-medium text-error" data-test="interview-edit-problem">{{ editProblem }}</p>
        <p v-if="editFailed" role="alert" class="m-0 text-[13px] font-medium text-error">{{ t.cv.interview.saveEditFailed }}</p>
        <p v-if="refuseFailed" role="alert" class="m-0 text-[13px] font-medium text-error">{{ t.cv.interview.refuseFailed }}</p>

        <section class="flex flex-col gap-3" data-test="interview-questions">
          <SectionLabel as="h2">{{ t.cv.interview.questions }}</SectionLabel>
          <template v-if="editing">
            <AppCard v-for="(question, index) in draft.questions" :key="question.id" padding="sm" class="flex flex-col gap-2">
              <UInput v-model="question.text" :aria-label="t.cv.interview.question(index + 1)" :maxlength="INTERVIEW_LIMITS.question" class="w-full" />
              <UTextarea v-model="question.why" :aria-label="t.cv.interview.why" :maxlength="INTERVIEW_LIMITS.why" autoresize :rows="2" class="w-full" />
              <UTextarea
                v-model="question.answer"
                :aria-label="t.cv.interview.answerLabel(index + 1)"
                :maxlength="INTERVIEW_LIMITS.sentence * INTERVIEW_LIMITS.sentences"
                autoresize
                :rows="3"
                class="w-full"
              />
              <AppButton :label="t.cv.interview.remove" kind="link" size="xs" class="self-start" @click="draft.questions.splice(index, 1)" />
            </AppCard>
          </template>
          <ol v-else class="m-0 flex list-none flex-col gap-2.5 p-0">
            <PrepAnswer
              v-for="question in ready.questions"
              :key="question.id"
              :question="question"
              :story="storyTitle(question.story)"
              :story-at="storyAt(question.story)"
              :missing="missingFor(question.text)"
              :profile="profile.data.value"
              :busy="refuse.isPending.value"
              @refuse="refuseSentence"
            />
          </ol>
        </section>

        <section v-if="ownStories" class="flex flex-col gap-3" data-test="interview-stories">
          <SectionLabel as="h2">{{ t.cv.interview.stories }}</SectionLabel>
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

        <section v-if="leftMissing.length && profile.data.value" class="flex flex-col gap-3" data-test="interview-missing">
          <SectionLabel as="h2">{{ t.cv.interview.missing }}</SectionLabel>
          <p class="m-0 text-sm font-medium text-muted">{{ t.cv.interview.missingIntro }}</p>
          <MissingFactCard v-for="item in leftMissing" :key="item.question" :question="item.question" :hint="item.hint" :about="item.about" :profile="profile.data.value" />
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
