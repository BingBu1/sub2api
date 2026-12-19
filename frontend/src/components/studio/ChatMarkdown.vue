<template>
  <div class="chat-markdown" v-html="html" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import DOMPurify from 'dompurify'
import { marked } from 'marked'

const props = defineProps<{ text: string }>()
// Render each stream snapshot independently. Never insert partial model HTML.
const html = computed(() => {
  const parsed = marked.parse(props.text, { async: false, gfm: true, breaks: true })
  const clean = DOMPurify.sanitize(parsed, {
    ALLOWED_TAGS: ['p', 'br', 'hr', 'em', 'strong', 'del', 'a', 'blockquote', 'ul', 'ol', 'li',
      'pre', 'code', 'table', 'thead', 'tbody', 'tr', 'th', 'td', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6'],
    ALLOWED_ATTR: ['href', 'title', 'start'],
    ALLOW_DATA_ATTR: false,
    ALLOW_ARIA_ATTR: false,
    RETURN_DOM_FRAGMENT: true
  })
  for (const a of clean.querySelectorAll<HTMLAnchorElement>('a[href]')) {
    a.target = '_blank'
    a.rel = 'noopener noreferrer'
  }
  const root = document.createElement('div')
  root.append(clean)
  return root.innerHTML
})
</script>

<style scoped>
.chat-markdown { overflow-wrap: anywhere; line-height: 1.65; }
.chat-markdown :deep(* + :is(p, ul, ol, pre, blockquote, table, hr, h1, h2, h3, h4, h5, h6)) { margin-top: .75em; }
.chat-markdown :deep(:is(h1,h2,h3,h4,h5,h6)) { font-weight: 650; font-size: 1.08em; }
.chat-markdown :deep(ul) { list-style: disc; padding-left: 1.4em; }
.chat-markdown :deep(ol) { list-style: decimal; padding-left: 1.55em; }
.chat-markdown :deep(blockquote) { border-left: 3px solid #94a3b8; padding-left: .8em; }
.chat-markdown :deep(a) { @apply text-primary-600 underline dark:text-primary-400; }
.chat-markdown :deep(pre), .chat-markdown :deep(table) { display: block; max-width: 100%; overflow-x: auto; }
.chat-markdown :deep(pre), .chat-markdown :deep(:not(pre) > code), .chat-markdown :deep(th) { background: rgb(127 139 158 / 12%); }
.chat-markdown :deep(pre) { border-radius: 12px; padding: .8em; }
.chat-markdown :deep(code) { font-size: .9em; }
.chat-markdown :deep(:not(pre) > code) { border-radius: 4px; padding: .1em .25em; }
.chat-markdown :deep(:is(th, td)) { border: 1px solid rgb(127 139 158 / 35%); padding: .4em .7em; min-width: 5em; }
</style>
