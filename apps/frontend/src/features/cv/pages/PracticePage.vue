<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { HTTPError } from 'ky'
import { ROUNDS, type Round } from '@/features/applications/api/applications.schema'
import A2uiSurface from '@/features/a2ui/A2uiSurface.vue'
import { practiceCatalog } from '@/features/a2ui/catalog/practice'
import type { ActionMessage } from '@/features/a2ui/protocol'
import AppAlert from '@/features/common/components/AppAlert.vue'
import AppButton from '@/features/common/components/AppButton.vue'
import EmptyState from '@/features/common/components/EmptyState.vue'
import LoadState from '@/features/common/components/LoadState.vue'
import PageHeader from '@/features/common/components/PageHeader.vue'
import { locale, t } from '@/features/common/i18n'
import { useJobQuery } from '@/features/jobs/composables/useJobs'
import { usePractice } from '../composables/usePractice'

const props = defineProps<{ id: string }>()
const route = useRoute()
const round = computed<Round>(() => ROUNDS.find(item => item === route.query.round) ?? 'technical')
const language = computed(() => locale.value)
const { data: job } = useJobQuery(() => props.id)
const { session, sessionId, messages, processor, status, start, act } = usePractice(() => props.id, language, round)

const loading = session.isPending
const failed = session.isError
const subtitle = computed(() => [job.value?.title, job.value?.company, t.value.applications.rounds[round.value]].filter(Boolean).join(' · '))
const prepAt = computed(() => ({ name: 'crashr-interview', params: { id: props.id }, query: { round: round.value } }))
const needsPrep = computed(() => start.error.value instanceof HTTPError && start.error.value.response.status === 409)
const startFailed = computed(() => start.isError.value && !needsPrep.value)
const drawing = computed(() => messages.isPending.value && !processor.value?.state.surfaceId)
const busy = computed(() => act.isPending.value || status.value === 'thinking')

const send = (message: ActionMessage) => act.mutate(message)
function startPractice() {
  act.reset()
  start.mutate()
}
</script>

<template>
  <div class="flex w-full flex-col gap-5">
    <PageHeader :title="t.cv.practice.title" :subtitle="subtitle || undefined" :back="prepAt" />

    <LoadState :loading="loading" :error="failed" :error-title="t.cv.practice.loadFailed" :retry-label="t.common.actions.retry" @retry="session.refetch()">
      <template v-if="processor">
        <USkeleton v-if="drawing" class="h-40 w-full rounded-[14px]" />
        <A2uiSurface :key="sessionId ?? ''" :processor="processor" :catalog="practiceCatalog" :busy="busy" @action="send" />
        <AppAlert v-if="act.isError.value" :title="t.cv.practice.actFailed" data-test="practice-act-failed" />
        <AppAlert v-if="startFailed" :title="t.cv.practice.startFailed" />
        <AppButton
          v-if="status === 'done'"
          :label="t.cv.practice.startAgain"
          kind="primary"
          class="self-start"
          :loading="start.isPending.value"
          data-test="practice-restart"
          @click="startPractice"
        />
      </template>
      <EmptyState v-else :title="t.cv.practice.title" :message="t.cv.practice.intro" icon="i-lucide-mic" data-test="practice-empty">
        <template #action>
          <AppAlert v-if="needsPrep" tone="warning" :title="t.cv.practice.needsPrep" data-test="practice-needs-prep" />
          <AppAlert v-if="startFailed" :title="t.cv.practice.startFailed" />
          <div class="flex flex-wrap gap-2">
            <AppButton :label="t.cv.practice.start" kind="primary" :loading="start.isPending.value" data-test="practice-start" @click="startPractice" />
            <AppButton v-if="needsPrep" :label="t.cv.practice.openPrep" :to="prepAt" data-test="practice-open-prep" />
          </div>
        </template>
      </EmptyState>
    </LoadState>
  </div>
</template>
