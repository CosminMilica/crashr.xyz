<script setup lang="ts">
import { computed, ref } from 'vue'
import { HTTPError } from 'ky'
import { useQueryClient } from '@tanstack/vue-query'
import { useToast } from '@nuxt/ui/composables'
import AppButton from '@/features/common/components/AppButton.vue'
import { formatTime, t } from '@/features/common/i18n'
import { cvApi } from '@/features/cv/api/cvApi'
import type { CvImport } from '@/features/cv/api/cv.schema'
import type { Profile } from '../api/profile.schema'
import { profileKeys, profileWritesSettled } from '../composables/useProfile'
import { applyImport, importPlan, IMPORT_SECTIONS, pickedAtFirst, type ImportItem, type ImportPlan } from '../cvImport'

const props = defineProps<{ profile: Profile }>()

const MAX_FILE = 5 * 1024 * 1024

const toast = useToast()
const client = useQueryClient()
const input = ref<HTMLInputElement>()
const open = ref(false)
const state = ref<'reading' | 'review' | 'failed' | 'applying'>('reading')
const problem = ref('')
const plan = ref<ImportPlan | null>(null)
const picked = ref(new Set<string>())
// A read the person closed the dialog on is left to finish unseen.
let reading = 0

const words = computed(() => t.value.profile.cvImport)
const groups = computed(() => IMPORT_SECTIONS
  .map(section => ({ section, title: t.value.profile.page.sections[section], items: plan.value?.items.filter(item => item.section === section) ?? [] }))
  .filter(group => group.items.length))
const known = computed(() => Object.values(plan.value?.known ?? {}).reduce((sum, n) => sum + n, 0))
const chosen = computed(() => plan.value?.items.filter(item => picked.value.has(item.key)) ?? [])

function title(item: ImportItem) {
  return item.write.kind === 'field' ? words.value.fields[item.write.field] : item.title
}

function toggle(key: string, on: boolean | 'indeterminate') {
  const next = new Set(picked.value)
  if (on === true) next.add(key)
  else next.delete(key)
  picked.value = next
}

function failure(result: CvImport) {
  if (result.reason === 'usage_limit' && result.until) return words.value.limit(formatTime(new Date(result.until)))
  if (result.reason === 'claude_failed') return words.value.failed
  return words.value.unavailable
}

async function read(event: Event) {
  const target = event.target as HTMLInputElement
  const file = target.files?.[0]
  target.value = ''
  if (!file) return
  if (file.size > MAX_FILE) {
    toast.add({ title: words.value.tooLarge, color: 'error', icon: 'i-lucide-circle-x' })
    return
  }
  open.value = true
  state.value = 'reading'
  const mine = ++reading
  try {
    const result = await cvApi.importCv(file)
    if (mine !== reading || !open.value) return
    if (result.status !== 'ready' || !result.draft) {
      problem.value = failure(result)
      state.value = 'failed'
      return
    }
    plan.value = importPlan(props.profile, result.draft)
    picked.value = pickedAtFirst(plan.value)
    state.value = 'review'
  }
  catch (error) {
    if (mine !== reading || !open.value) return
    const status = error instanceof HTTPError ? error.response.status : 0
    problem.value = status === 422 ? words.value.unreadable : status === 409 ? words.value.busy : words.value.failed
    state.value = 'failed'
  }
}

async function apply() {
  const items = chosen.value
  state.value = 'applying'
  await profileWritesSettled()
  const failed = await applyImport(props.profile, items)
  await client.invalidateQueries({ queryKey: profileKeys.me })
  open.value = false
  if (failed) toast.add({ title: words.value.partly(failed), color: 'warning', icon: 'i-lucide-triangle-alert' })
  else toast.add({ title: words.value.done(items.length), color: 'success', icon: 'i-lucide-circle-check' })
}

function choose() {
  input.value?.click()
}
</script>

<template>
  <AppButton icon="i-lucide-file-up" :label="words.button" :title="words.choose" data-test="cv-import" @click="choose" />
  <input
    ref="input"
    type="file"
    accept=".pdf,.docx,application/pdf,application/vnd.openxmlformats-officedocument.wordprocessingml.document"
    class="hidden"
    data-test="cv-import-file"
    @change="read"
  >
  <UModal
    :open="open"
    :title="words.title"
    :description="state === 'review' ? words.review : words.privacy"
    :dismissible="state !== 'applying'"
    :ui="{ content: 'sm:max-w-2xl' }"
    @update:open="open = $event"
  >
    <template #body>
      <div v-if="state === 'reading' || state === 'applying'" class="flex items-center gap-3 py-6 text-muted" data-test="cv-import-busy" aria-live="polite">
        <UIcon name="i-lucide-loader-circle" class="size-5 shrink-0 animate-spin" />
        <span>{{ state === 'reading' ? words.reading : words.applying }}</span>
      </div>
      <p v-else-if="state === 'failed'" class="m-0 py-2 text-error" data-test="cv-import-problem">
        {{ problem }}
      </p>
      <div v-else class="flex flex-col gap-4" data-test="cv-import-review">
        <p v-if="!groups.length" class="m-0 text-muted" data-test="cv-import-nothing">
          {{ words.nothingNew }}
        </p>
        <section v-for="group in groups" :key="group.section" class="flex flex-col gap-2" :data-test="`cv-import-${group.section}`">
          <h3 class="m-0 text-[13px] font-extrabold uppercase tracking-wide text-toned">
            {{ group.title }}
          </h3>
          <ul class="m-0 flex list-none flex-col gap-2 p-0">
            <li v-for="item in group.items" :key="item.key" class="rounded-lg border border-default px-3 py-2" data-test="cv-import-item">
              <UCheckbox :model-value="picked.has(item.key)" :label="title(item)" @update:model-value="toggle(item.key, $event)">
                <template #description>
                  <span v-if="item.detail" class="block break-words">{{ item.detail }}</span>
                  <span v-if="item.current" class="block text-warning" data-test="cv-import-current">{{ words.now(item.current) }}</span>
                </template>
              </UCheckbox>
            </li>
          </ul>
        </section>
        <p v-if="known" class="m-0 text-[13px] text-muted" data-test="cv-import-known">
          {{ words.known(known) }}
        </p>
      </div>
    </template>
    <template #footer>
      <div class="flex w-full flex-wrap justify-end gap-2.5">
        <template v-if="state === 'review'">
          <AppButton :label="words.cancel" @click="open = false" />
          <AppButton kind="primary" :label="words.apply(chosen.length)" :disabled="!chosen.length" data-test="cv-import-apply" @click="apply" />
        </template>
        <template v-else-if="state === 'failed'">
          <AppButton :label="words.close" @click="open = false" />
          <AppButton kind="primary" :label="words.another" @click="choose" />
        </template>
        <AppButton v-else-if="state === 'reading'" :label="words.cancel" @click="open = false" />
      </div>
    </template>
  </UModal>
</template>
