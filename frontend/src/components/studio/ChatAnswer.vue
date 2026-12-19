<template>
  <p v-if="!drawing" class="whitespace-pre-wrap break-words leading-relaxed">{{ text }}</p>
  <div v-else class="space-y-2 break-words leading-relaxed">
    <p v-if="drawing.before" class="whitespace-pre-wrap">{{ drawing.before }}</p>
    <img
      v-if="preview && !failed"
      :src="preview"
      :alt="t('studio.svgPreview')"
      class="max-h-[42dvh] max-w-full rounded-xl border bg-white object-contain"
      @error="failed = true"
    />
    <p v-else class="text-sm text-gray-500">{{ t(streaming ? 'studio.svgPending' : 'studio.svgUnavailable') }}</p>
    <details v-if="!streaming" class="text-sm">
      <summary class="cursor-pointer text-primary-600 dark:text-primary-400">{{ t('studio.svgSource') }}</summary>
      <pre class="mt-2 max-h-56 overflow-auto rounded-lg bg-gray-100 p-3 text-xs dark:bg-dark-800">{{ text }}</pre>
    </details>
    <p v-if="drawing.after" class="whitespace-pre-wrap">{{ drawing.after }}</p>
    <p v-if="!streaming" class="text-xs text-gray-500">
      {{ t('studio.svgHint') }}
      <RouterLink to="/studio/image" class="text-primary-600 underline dark:text-primary-400">{{ t('studio.openImage') }}</RouterLink>
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { sanitizeSvg } from '@/utils/sanitize'

const props = defineProps<{ text: string; streaming: boolean }>()
const { t } = useI18n()
const failed = ref(false)
const drawing = computed(() => {
  const text = props.text
  const start = text.search(/<svg(?=[\s>])/i)
  if (start < 0) {
    // A truncated local reply can contain paths but no outer SVG element.
    return /<path\s+[^>]*\bd\s*=\s*["']\s*[mM]\s*[-.\d]/i.test(text)
      ? { before: '', source: '', after: '' }
      : null
  }
  const end = text.toLowerCase().lastIndexOf('</svg>')
  const before = text.slice(0, start).replace(/(?:```(?:svg|xml|html)?\s*)?(?:<\?xml[^>]*>\s*)?$/i, '').trim()
  const source = end > start ? text.slice(start, end + 6) : ''
  const after = source ? text.slice(end + 6).replace(/^\s*```/, '').trim() : ''
  return { before, source, after }
})

// Keep the model output out of the page DOM. Only load a complete, sanitized
// SVG in an image context and leave the saved reply untouched.
const preview = computed(() => {
  const source = drawing.value?.source
  if (props.streaming || !source || source.length > 500000) return ''
  const xml = new DOMParser().parseFromString(source, 'image/svg+xml')
  const root = xml.documentElement
  if (root.localName !== 'svg' || xml.querySelector('parsererror')) return ''
  root.setAttribute('xmlns', 'http://www.w3.org/2000/svg')
  const clean = sanitizeSvg(root.outerHTML)
  return clean ? `data:image/svg+xml;charset=utf-8,${encodeURIComponent(clean)}` : ''
})
watch(preview, () => { failed.value = false })
</script>
