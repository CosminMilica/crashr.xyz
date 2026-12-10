<script setup lang="ts">
import { computed, useId } from 'vue'
import type { ComponentOf } from '../../protocol'
import { useSurface } from '../../surface'

const props = defineProps<{ node: ComponentOf<'TextField'>, trail: string[] }>()
const { processor, busy } = useSurface()

/** The longest answer the practice service takes. */
const MAX = 3000
const fieldId = useId()
const label = computed(() => processor.text(props.node.label))
const placeholder = computed(() => processor.text(props.node.placeholder) || undefined)
const value = computed({
  get: () => String(processor.read(props.node.value['@path']) ?? ''),
  set: (text: string) => processor.write(props.node.value['@path'], text),
})
</script>

<template>
  <div class="flex flex-col gap-1.5">
    <label :for="fieldId" class="text-[13px] font-bold">{{ label }}</label>
    <UTextarea
      v-if="node.variant !== 'shortText'"
      :id="fieldId"
      v-model="value"
      :aria-label="label"
      :placeholder="placeholder"
      :maxlength="MAX"
      :disabled="busy"
      autoresize
      :rows="5"
      class="w-full"
    />
    <UInput v-else :id="fieldId" v-model="value" :aria-label="label" :placeholder="placeholder" :maxlength="MAX" :disabled="busy" class="w-full" />
  </div>
</template>
