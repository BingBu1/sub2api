<template>
  <section class="batch-results" :aria-label="t('studio.batchNumber', { number })">
    <header class="batch-heading">
      <strong>{{ t('studio.batchNumber', { number }) }}</strong>
      <span role="status">{{ t('studio.batchProgress', { done, total: rows.length }) }}</span>
    </header>
    <progress class="w-full accent-primary-500" :value="done" :max="rows.length" />
    <div class="batch-grid">
      <article v-for="row in rows" :key="row.id" class="batch-card">
        <header class="batch-heading">
          <strong>#{{ row.batchIndex }}</strong>
          <span :class="{ 'text-red-600 dark:text-red-400': row.status === 'failed' }">{{ label(row) }}</span>
        </header>
        <div v-if="row.images?.length" class="batch-images">
          <figure v-for="(src, index) in row.images" :key="index">
            <button type="button" class="block w-full" :aria-label="t('studio.batchPreview')" @click="preview = src">
              <img :src="src" :alt="row.prompt" loading="lazy" referrerpolicy="no-referrer" />
            </button>
            <a :href="src" :download="'image-' + row.batchIndex + '-' + (index + 1)" target="_blank" rel="noopener noreferrer" class="text-primary-600 dark:text-primary-400">{{ t('studio.download') }}</a>
          </figure>
        </div>
        <div v-else class="batch-placeholder" aria-hidden="true">{{ row.status === 'failed' ? '!' : '◇' }}</div>
        <p class="line-clamp-2 break-words" :title="row.prompt">{{ row.prompt }}</p>
        <p v-if="row.error" class="break-words text-red-600 dark:text-red-400">
          {{ row.imageSaveFailed ? t(row.refunded ? 'studio.imageRefundSuccess' : 'studio.imageRefundPending') : row.error }}
          <span v-if="row.refunded" class="ml-1 rounded bg-emerald-100 px-1.5 py-0.5 text-xs text-emerald-800 dark:bg-emerald-900 dark:text-emerald-200">{{ t('studio.refunded') }}</span>
        </p>
      </article>
    </div>
    <BaseDialog :show="!!preview" :title="t('studio.imageResult')" width="extra-wide" @close="preview = ''">
      <img v-if="preview" :src="preview" class="mx-auto max-h-[76vh] object-contain" :alt="t('studio.imageResult')" referrerpolicy="no-referrer" />
    </BaseDialog>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import type { Turn } from './storage'

const props = defineProps<{ rows: Turn[]; number: number }>()
const { t } = useI18n()
const preview = ref('')
const done = computed(() => props.rows.filter(row => row.status === 'ready').length)
function label(row: Turn) {
  if (row.status === 'failed') return t('studio.batchFailed')
  if (row.status === 'ready') return t('studio.batchReady')
  if (row.batchState === 'queued') return t('studio.batchQueued')
  if (row.batchState === 'submitted') return t('studio.batchSubmitted')
  return t('studio.batchGenerating')
}
</script>

<style scoped>
.batch-results { min-width: 0; color: var(--ink); font-size: .875rem; }
.batch-heading { display: flex; align-items: center; justify-content: space-between; gap: .5rem; }
.batch-results progress { height: .35rem; display: block; margin: .6rem 0 1rem; }
.batch-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 11rem), 1fr)); gap: .8rem; }
.batch-card { display: flex; flex-direction: column; gap: .6rem; min-width: 0; padding: .8rem; border: 1px solid var(--line); border-radius: 1rem; }
.batch-card header { font-size: .8rem; color: var(--muted); }
.batch-images { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: .4rem; font-size: .75rem; }
.batch-images figure:only-child { grid-column: 1 / -1; }
.batch-images img, .batch-placeholder { aspect-ratio: 1; width: 100%; border-radius: .65rem; object-fit: contain; background: var(--field); }
.batch-placeholder { display: grid; place-items: center; font-size: 2rem; color: var(--muted); }
</style>
