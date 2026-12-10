<script setup lang="ts">
import type { Size } from './kit'
import AppButton from './AppButton.vue'

withDefaults(defineProps<{ label: string, pressed: boolean, size?: Size }>(), { size: 'md' })
defineEmits<{ toggle: [] }>()
</script>

<template>
  <AppButton :label="label" :aria-pressed="pressed" :kind="pressed ? 'primary' : 'secondary'" :size="size" class="px-4" @click="$emit('toggle')" />
</template>
