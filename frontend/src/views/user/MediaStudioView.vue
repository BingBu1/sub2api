<template>
  <AppLayout>
    <main v-if="auth.user" :key="auth.user.id" class="studio-page mx-auto max-w-screen-2xl">
      <header class="studio-hero" :class="{ 'studio-media-hero': mode !== 'canvas' }">
        <div class="studio-hero-brand">
          <p class="studio-hero-eyebrow">{{ t(`studio.hero.${mode}.eyebrow`) }}</p>
          <h1 class="studio-hero-title">
            <span class="studio-hero-title-ink">Zip</span>
            <span class="studio-hero-title-accent">{{ heroTitle }}</span>
          </h1>
          <p class="studio-hero-lead">{{ t(batch ? 'studio.hero.image.batchLead' : `studio.hero.${mode}.lead`) }}</p>
        </div>
        <div v-if="mode !== 'canvas'" class="studio-hero-meta" aria-hidden="true">
          <span>{{ t('studio.hero.engines') }}</span>
          <strong>{{ engines }}</strong>
        </div>
        <div class="studio-hero-actions">
          <RouterLink
            v-if="mode === 'image'"
            :to="batch ? '/studio/image' : { path: '/studio/image', query: { batch: '1' } }"
            class="studio-action is-toggle"
          >
            <Icon :name="batch ? 'sparkles' : 'grid'" size="sm" />{{ t(batch ? 'studio.singleMode' : 'studio.batchImage') }}
          </RouterLink>
          <RouterLink
            v-if="mode === 'image' && canUseBatchImage && !auth.isSimpleMode"
            to="/batch-image"
            class="studio-action"
          >
            <Icon name="clock" size="sm" />{{ t('studio.batchTasks') }}
          </RouterLink>
          <RouterLink to="/api-docs" class="studio-action">
            <Icon name="document" size="sm" />{{ t('studio.apiDocs') }}
          </RouterLink>
        </div>
      </header>
      <StudioCanvas v-if="mode === 'canvas'" :owner="auth.user.id" />
      <StudioChat v-else :key="mode" :owner="auth.user.id" :mode="mode" :batch="batch" :allow-batch-tasks="canUseBatchImage && !auth.isSimpleMode" />
    </main>
  </AppLayout>
</template>
<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { useBatchImageAccess } from '@/composables/useBatchImageAccess'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import StudioCanvas from '@/components/studio/StudioCanvas.vue'
import StudioChat from '@/components/studio/StudioChat.vue'
const props = defineProps<{ mode: 'image' | 'video' | 'canvas' }>()
const auth = useAuthStore(),
  { t } = useI18n(),
  { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()
const route = useRoute()
const batch = computed(() => props.mode === 'image' && route.query.batch === '1')
const heroTitle = computed(() => ({ image: 'Image Studio', video: 'Video Studio', canvas: 'Canvas' })[props.mode])
const engines = computed(
  () =>
    ({
      image: 'GPT Image / Nano Banana / Seedream',
      video: 'Seedance / Grok Video',
      canvas: ''
    })[props.mode]
)
onMounted(() => void refreshBatchImageAccess())
</script>
<style scoped>
@media (width < 1024px) {
  .studio-hero.studio-media-hero { display: none; }
}
.studio-page {
  --studio-ink: #14213d;
  display: grid;
  gap: 1.25rem;
}
.studio-hero {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 1rem;
  align-items: end;
  padding: 0.25rem 0.25rem 0;
}
@media (min-width: 768px) {
  .studio-hero {
    grid-template-columns: auto auto minmax(0, 1fr);
    gap: 0 1.75rem;
  }
}
.studio-hero-eyebrow {
  margin: 0 0 0.375rem;
  font-size: 0.6875rem;
  font-weight: 700;
  letter-spacing: 0.16em;
  text-transform: uppercase;
  @apply text-primary-600 dark:text-primary-300;
}
.studio-hero-title {
  display: flex;
  flex-wrap: wrap;
  gap: 0 0.3em;
  margin: 0;
  font-size: clamp(1.875rem, 1.2rem + 2.4vw, 2.75rem);
  font-weight: 800;
  line-height: 1.05;
  letter-spacing: -0.025em;
}
.studio-hero-title-ink {
  color: var(--studio-ink);
}
.studio-hero-title-accent {
  background: linear-gradient(100deg, theme('colors.primary.500') 10%, theme('colors.primary.700') 90%);
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
}
.studio-hero-title-ink:is(.dark *) {
  color: #f3f6fc;
}
.studio-hero-title-accent:is(.dark *) {
  background-image: linear-gradient(100deg, theme('colors.primary.300') 10%, theme('colors.primary.400') 90%);
}
.studio-hero-lead {
  margin: 0.5rem 0 0;
  font-size: 0.875rem;
  @apply text-gray-500 dark:text-gray-400;
}
.studio-hero-meta {
  display: none;
}
@media (min-width: 768px) {
  .studio-hero-meta {
    display: grid;
    gap: 0.25rem;
    align-self: stretch;
    align-content: end;
    padding: 0.25rem 0 0.125rem 1.75rem;
    border-left: 1px solid;
    font-size: 0.6875rem;
    line-height: 1.4;
    @apply border-gray-200 text-gray-500 dark:border-dark-600 dark:text-gray-400;
  }
  .studio-hero-meta strong {
    max-width: 20rem;
    font-weight: 600;
    color: var(--studio-ink);
  }
  .studio-hero-meta strong:is(.dark *) {
    color: #e5ebf5;
  }
}
.studio-hero-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 0.625rem;
}
@media (min-width: 768px) {
  .studio-hero-actions {
    grid-column: -2;
    justify-content: flex-end;
    align-self: center;
  }
}
.studio-action {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.5rem 1rem;
  border: 1px solid;
  border-radius: 0.875rem;
  font-size: 0.8125rem;
  font-weight: 650;
  box-shadow:
    0 1px 0 rgb(255 255 255 / 0.9) inset,
    0 6px 16px -8px rgb(20 33 61 / 0.25);
  transition:
    border-color 0.15s,
    box-shadow 0.15s;
  @apply border-primary-200 bg-white text-primary-700 dark:border-primary-800 dark:bg-dark-800 dark:text-primary-300;
}
.studio-action.is-toggle {
  @apply bg-primary-50 dark:bg-primary-900/30;
}
.studio-action:hover {
  box-shadow:
    0 1px 0 rgb(255 255 255 / 0.9) inset,
    0 10px 22px -10px rgb(40 79 181 / 0.45);
  @apply border-primary-300;
}
.studio-action:focus-visible {
  outline: 2px solid theme('colors.primary.500');
  outline-offset: 2px;
}
</style>
