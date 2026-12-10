<script setup lang="ts">
import { ref, watch } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import { t } from '@/features/common/i18n'
import { cleanList } from '../api/profile.schema'

const props = withDefaults(defineProps<{ items: string[], label: string, placeholder: string, maxlength?: number, max?: number }>(), { maxlength: 60, max: 100 })
const emit = defineEmits<{ change: [items: string[]] }>()
const draft = ref('')
const refusal = ref('')

watch(draft, () => { refusal.value = '' })

function add() {
  const value = draft.value.trim()
  if (!value) return
  const existing = props.items.find(item => item.toLowerCase() === value.toLowerCase())
  if (existing) {
    refusal.value = t.value.profile.entry.already(existing)
    return
  }
  if (props.items.length >= props.max) {
    refusal.value = t.value.profile.entry.tooMany(props.max)
    return
  }
  draft.value = ''
  emit('change', cleanList([...props.items, value]))
}
</script>

<template>
  <ul v-if="items.length" class="-mx-0.5 flex flex-wrap">
    <li v-for="item in items" :key="item">
      <button type="button" class="flex min-h-11 items-center px-0.5" :aria-label="t.profile.entry.remove(item)" @click="emit('change', items.filter(other => other !== item))">
        <span class="flex h-8 items-center gap-1.5 rounded-lg bg-accented px-3 text-sm font-extrabold text-highlighted">
          {{ item }}<span aria-hidden="true" class="text-[15px] opacity-60">×</span>
        </span>
      </button>
    </li>
  </ul>
  <form class="flex items-start gap-2" @submit.prevent="add">
    <UFormField :label="label" :error="refusal || undefined" :ui="{ label: 'sr-only' }" class="min-w-0 flex-1">
      <UInput v-model="draft" :placeholder="placeholder" :maxlength="maxlength" class="w-full" />
    </UFormField>
    <AppButton kind="inverted" type="submit" :label="t.profile.entry.add" class="px-[18px]" />
  </form>
</template>
