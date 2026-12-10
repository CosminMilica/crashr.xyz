<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import AppBadge from '@/features/common/components/AppBadge.vue'
import AppButton from '@/features/common/components/AppButton.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import EmptyState from '@/features/common/components/EmptyState.vue'
import LoadState from '@/features/common/components/LoadState.vue'
import PageHeader from '@/features/common/components/PageHeader.vue'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import { locale, t } from '@/features/common/i18n'
import ProfileGate from '@/features/profile/components/ProfileGate.vue'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import { readyForClaude } from '@/features/profile/readiness'
import { INTERVIEW_LIMITS, type Story, type StoryEdit } from '../api/cv.schema'
import { letterFailure } from '../authorship'
import { useStoryBankMutations, useStoryBankQuery } from '../composables/useInterviewPrep'

const route = useRoute()
const language = computed(() => locale.value)
const { data: bank, isPending, isError, refetch } = useStoryBankQuery(language)
const { write, edit, remove } = useStoryBankMutations(language)
const profile = useProfileQuery()
const enough = computed(() => !profile.data.value || readyForClaude(profile.data.value))

const PARTS = ['situation', 'task', 'action', 'result', 'reflection'] as const
const partLabel = (part: typeof PARTS[number]) => (part === 'reflection' ? t.value.cv.stories.reflection : t.value.cv.interview.star[part])
const ready = computed(() => (bank.value?.status === 'ready' ? bank.value : null))

const editing = ref<string | null>(null)
const draft = ref<StoryEdit>({ title: '', situation: '', task: '', action: '', result: '', reflection: '' })
const removing = ref<string | null>(null)
const failed = ref<'' | 'save' | 'remove'>('')
function startEditing(story: Story) {
  const { title, situation, task, action, result, reflection } = story
  draft.value = { title, situation, task, action, result, reflection }
  failed.value = ''
  removing.value = null
  editing.value = story.id
}
function saveStory(id: string) {
  failed.value = ''
  edit.mutate({ id, story: draft.value }, {
    onSuccess: () => { editing.value = null },
    onError: () => { failed.value = 'save' },
  })
}
function removeStory(id: string) {
  failed.value = ''
  remove.mutate(id, {
    onSuccess: () => { removing.value = null },
    onError: () => { failed.value = 'remove' },
  })
}

watch(() => ready.value?.stories.length, async () => {
  await nextTick()
  if (route.hash) document.getElementById(route.hash.slice(1))?.scrollIntoView?.({ block: 'start' })
}, { immediate: true })
</script>

<template>
  <div class="flex w-full flex-col gap-5">
    <PageHeader :title="t.cv.stories.title" :subtitle="t.cv.stories.intro" :back="{ name: 'crashr-applications' }" />

    <LoadState :loading="isPending" :error="isError" :error-title="t.cv.stories.loadFailed" @retry="refetch()">
      <section v-if="bank?.status === 'writing'" class="flex flex-col gap-2" data-test="stories-writing">
        <p class="m-0 text-sm font-semibold">{{ t.cv.stories.writing }}</p>
        <USkeleton class="h-3 w-full" />
        <USkeleton class="h-3 w-11/12" />
        <USkeleton class="h-3 w-4/5" />
      </section>

      <template v-else-if="ready">
        <div class="flex flex-wrap items-center gap-2" data-test="stories-actions">
          <AppButton :label="t.cv.stories.writeAgain" kind="ghost" :loading="write.isPending.value" @click="write.mutate()" />
        </div>
        <p v-if="failed" role="alert" class="m-0 text-[13px] font-medium text-error">{{ failed === 'save' ? t.cv.stories.saveFailed : t.cv.stories.removeFailed }}</p>
        <EmptyState v-if="!ready.stories.length" :message="t.cv.stories.empty" size="sm" />

        <AppCard
          v-for="story in ready.stories"
          :id="`story-${story.id}`"
          :key="story.id"
          as="article"
          padding="md"
          :tone="story.status === 'rewrite' ? 'warning' : 'default'"
          class="flex flex-col gap-3"
          data-test="story"
        >
          <template v-if="editing === story.id">
            <UFormField :label="t.cv.stories.storyTitle">
              <UInput v-model="draft.title" :maxlength="INTERVIEW_LIMITS.title" class="w-full" />
            </UFormField>
            <UFormField v-for="part in PARTS" :key="part" :label="partLabel(part)">
              <UTextarea v-model="draft[part]" :maxlength="INTERVIEW_LIMITS.part" autoresize :rows="2" class="w-full" />
            </UFormField>
            <div class="flex flex-wrap gap-2">
              <AppButton :label="t.cv.stories.save" kind="primary" :disabled="!draft.title.trim()" :loading="edit.isPending.value" @click="saveStory(story.id)" />
              <AppButton :label="t.cv.stories.cancel" kind="ghost" @click="editing = null" />
            </div>
          </template>

          <template v-else>
            <div class="flex flex-wrap items-start justify-between gap-2">
              <div class="flex min-w-0 flex-col gap-1">
                <h2 class="m-0 text-lg font-extrabold">{{ story.title }}</h2>
                <p v-if="story.from" class="m-0 text-xs font-bold text-muted">{{ t.cv.interview.from(story.from) }}</p>
              </div>
              <div class="flex flex-wrap gap-1.5">
                <AppBadge v-if="story.status === 'rewrite'" :label="t.cv.stories.rewrite" tone="warning" data-test="story-rewrite" />
                <AppBadge v-if="story.edited_at" :label="t.cv.stories.edited" />
              </div>
            </div>
            <p v-if="story.status === 'rewrite'" class="m-0 text-[13px] font-semibold text-warning">{{ t.cv.stories.rewriteHint }}</p>
            <dl class="m-0 flex flex-col gap-2">
              <div v-for="part in PARTS" :key="part" class="flex flex-col gap-0.5">
                <SectionLabel as="dt">{{ partLabel(part) }}</SectionLabel>
                <dd class="m-0 text-sm leading-relaxed font-medium">{{ story[part] }}</dd>
              </div>
            </dl>
            <p v-if="story.topics.length" class="m-0 text-xs font-semibold text-muted">{{ t.cv.stories.topics }}: {{ story.topics.join(', ') }}</p>
            <div v-if="removing === story.id" role="alert" class="flex flex-wrap items-center gap-2 text-sm font-semibold">
              <span>{{ t.cv.stories.confirmRemove(story.title) }}</span>
              <AppButton :label="t.cv.stories.remove" size="sm" kind="danger-solid" :loading="remove.isPending.value" @click="removeStory(story.id)" />
              <AppButton :label="t.cv.stories.cancel" size="sm" kind="ghost" @click="removing = null" />
            </div>
            <div v-else class="flex flex-wrap gap-2">
              <AppButton :label="t.cv.stories.edit" :aria-label="t.cv.stories.editLabel(story.title)" icon="i-lucide-pencil" size="sm" @click="startEditing(story)" />
              <AppButton :label="t.cv.stories.remove" :aria-label="t.cv.stories.removeLabel(story.title)" kind="danger-ghost" size="sm" @click="removing = story.id" />
            </div>
          </template>
        </AppCard>
      </template>

      <template v-else>
        <p v-if="bank?.status === 'failed'" class="m-0 text-sm font-medium text-muted" data-test="stories-failed">{{ letterFailure(bank, t.cv.stories.off) }}</p>
        <ProfileGate v-if="!enough && profile.data.value" :profile="profile.data.value" />
        <AppButton
          v-else
          :label="bank?.status === 'failed' ? t.common.actions.retry : t.cv.stories.write"
          kind="primary"
          :loading="write.isPending.value"
          size="lg"
          class="self-start"
          data-test="stories-write"
          @click="write.mutate()"
        />
      </template>
    </LoadState>
  </div>
</template>
