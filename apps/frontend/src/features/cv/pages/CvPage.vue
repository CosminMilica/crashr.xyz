<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { atLeast } from '@/features/applications/api/applications.schema'
import { useApplicationMutations, useApplicationStatuses } from '@/features/applications/composables/useApplications'
import { saveFile } from '@/features/common/download'
import AppButton from '@/features/common/components/AppButton.vue'
import LoadState from '@/features/common/components/LoadState.vue'
import PageHeader from '@/features/common/components/PageHeader.vue'
import SegmentedControl from '@/features/common/components/SegmentedControl.vue'
import { t } from '@/features/common/i18n'
import AtsCard from '../components/AtsCard.vue'
import CvPaper from '../components/CvPaper.vue'
import LetterCard from '../components/LetterCard.vue'
import TailoringCard from '../components/TailoringCard.vue'
import TemplatePicker from '../components/TemplatePicker.vue'
import { authorshipLine } from '../authorship'
import { useCvTemplate, useLatestCvQuery } from '../composables/useCv'
import { useProfilePhoto, useProfileQuery } from '@/features/profile/composables/useProfile'
import { cvApi } from '../api/cvApi'

const props = defineProps<{ id: string }>()
const router = useRouter()
const route = useRoute()
const { data: cv, isPending, isError, refetch } = useLatestCvQuery(() => props.id)
const { statuses } = useApplicationStatuses()
const { setStatus } = useApplicationMutations()
const mode = ref<'profile' | 'tailored'>('tailored')
const modes = computed(() => [{ value: 'profile' as const, label: t.value.cv.cvPage.profileVersion }, { value: 'tailored' as const, label: t.value.cv.cvPage.tailored }])
const template = useCvTemplate()

const applied = computed(() => atLeast(statuses.value.get(props.id), 'applied'))
const document = computed(() => (cv.value ? cv.value[mode.value] : null))

const { data: profile } = useProfileQuery()
const hasPhoto = computed(() => profile.value?.has_photo ?? false)
const photo = useProfilePhoto(hasPhoto)

const downloading = ref<'pdf' | 'docx' | ''>('')
const downloadFailed = ref(false)
/** Downloads the version on screen, as the cv service renders it. */
async function download(format: 'pdf' | 'docx') {
  if (!cv.value) return
  downloading.value = format
  downloadFailed.value = false
  try {
    saveFile(await cvApi.file(cv.value.id, format, mode.value, template.value))
  }
  catch {
    downloadFailed.value = true
  }
  finally {
    downloading.value = ''
  }
}
</script>

<template>
  <div class="w-full">
    <LoadState
      v-if="isPending || (isError && cv === undefined)"
      :loading="isPending"
      :error="isError"
      :error-title="t.cv.cvPage.loadFailed"
      :retry-label="t.common.actions.retry"
      size="lg"
      @retry="refetch()"
    />
    <div v-else-if="!cv || !document" class="flex flex-col gap-2.5 pt-6">
      <PageHeader :title="t.cv.cvPage.emptyTitle" :subtitle="t.cv.cvPage.emptyText" />
      <AppButton :to="{ name: 'crashr-job-add' }" :label="t.cv.cvPage.addJob" kind="primary" size="lg" block class="mt-2" />
    </div>
    <div v-else class="flex flex-col gap-4 min-[900px]:grid min-[900px]:grid-cols-[380px_minmax(0,1fr)] min-[900px]:items-start min-[900px]:gap-x-12">
      <div class="contents min-[900px]:col-start-1 min-[900px]:row-start-1 min-[900px]:flex min-[900px]:flex-col min-[900px]:gap-4">
        <AppButton :to="{ name: 'crashr-applications' }" :label="t.cv.cvPage.applications" icon="i-lucide-chevron-left" kind="ghost" class="order-0 self-start px-1 text-toned" />
        <PageHeader :title="t.cv.cvPage.ready" :subtitle="t.cv.cvPage.forJob(cv.job_title, cv.company)" class="order-1 -mt-2.5">
          <p class="m-0 text-[13px] font-medium text-dimmed" data-test="written-by">{{ authorshipLine(cv) }}</p>
        </PageHeader>
        <SegmentedControl v-model="mode" :options="modes" :label="t.cv.cvPage.version" block class="order-2" />
        <div class="order-2 flex flex-col gap-1.5">
          <span class="text-[13px] font-bold text-muted">{{ t.cv.cvPage.template }}</span>
          <TemplatePicker v-model="template" />
        </div>
        <AtsCard v-if="mode === 'tailored'" :ats="cv.ats" class="order-3" @improve="router.push({ name: 'crashr-prep', params: { id } })" />
        <TailoringCard v-if="mode === 'tailored' && cv.tailoring" :tailoring="cv.tailoring" class="order-3" />
        <div class="order-6 flex flex-col gap-2.5">
          <div class="flex gap-2">
            <AppButton :label="t.cv.cvPage.downloadPdf" :loading="downloading === 'pdf'" kind="primary" size="lg" class="flex-1 justify-center" @click="download('pdf')" />
            <AppButton label="DOCX" :loading="downloading === 'docx'" size="lg" @click="download('docx')" />
          </div>
          <p v-if="downloadFailed" role="alert" class="m-0 text-center text-[13px] font-bold text-ember-400">{{ t.cv.cvPage.downloadFailed }}</p>
          <span class="text-center text-xs font-medium text-muted">{{ cv.file_name }}</span>
          <AppButton
            :label="applied ? t.cv.cvPage.applied : t.cv.cvPage.markApplied"
            :kind="applied ? 'soft' : 'secondary'"
            size="lg"
            block
            :disabled="applied"
            @click="setStatus.mutate({ jobId: id, status: 'applied' })"
          />
        </div>
      </div>
      <div class="contents min-[900px]:col-start-2 min-[900px]:row-start-1 min-[900px]:flex min-[900px]:flex-col min-[900px]:gap-4">
        <AppButton
          v-if="mode === 'tailored' && cv.tailored"
          :to="{ name: 'crashr-cv-edit', params: { id } }"
          :label="t.cv.editor.edit"
          icon="i-lucide-pencil"
          class="order-4 self-end"
        />
        <CvPaper class="order-4" :document="document" :template="template" :photo="photo" :highlights="mode === 'tailored' ? cv.highlights : []" />
        <p v-if="mode === 'tailored'" class="order-5 m-0 text-[13px] leading-normal font-medium text-muted">
          <mark class="rounded-md bg-crashr-200 px-1.5 py-px font-extrabold text-crashr-950">{{ t.cv.cvPage.highlighted }}</mark>
          {{ t.cv.cvPage.highlightNote }}
        </p>
        <LetterCard class="order-7" :cv-id="cv.id" :template="template" :start="route.query.letter === 'follow_up' ? 'follow_up' : undefined" />
      </div>
    </div>
  </div>
</template>
