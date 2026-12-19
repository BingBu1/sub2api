<template>
  <img :src="src" :alt="alt" loading="lazy" class="h-14 w-14 rounded-lg border border-gray-200 object-cover dark:border-dark-600" />
</template>
<script setup lang="ts">
import { ref, watch } from 'vue'
const props = defineProps<{ blob: Blob; alt: string }>()
const src = ref('')
watch(() => props.blob, (blob, _, cleanup) => {
  const url = URL.createObjectURL(blob)
  src.value = url
  cleanup(() => URL.revokeObjectURL(url))
}, { immediate: true })
</script>
