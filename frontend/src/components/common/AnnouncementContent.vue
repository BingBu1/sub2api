<template>
  <div class="markdown-body [overflow-wrap:anywhere]" v-html="renderedContent"></div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import '@/styles/announcement-markdown.css'

const props = defineProps<{ content: string }>()
const renderedContent = computed(() => DOMPurify.sanitize(
  marked.parse(props.content, { breaks: true, gfm: true, async: false }),
))
</script>
