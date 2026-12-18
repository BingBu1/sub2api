<template>
  <AppLayout>
    <main class="mx-auto max-w-screen-xl space-y-3" v-if="auth.user" :key="auth.user.id">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-gray-200 dark:border-dark-700">
        <nav class="flex flex-wrap gap-1" :aria-label="t('studio.group')">
          <RouterLink
            v-for="tab in tabs"
            :key="tab"
            :to="`/studio/${tab}`"
            class="border-b-2 border-transparent px-3 py-2.5 text-sm"
            active-class="!border-primary-500 font-semibold text-primary-600 dark:text-primary-400"
            >{{ t(`studio.${tab}`) }}</RouterLink
          >
        </nav>
        <div class="flex flex-wrap items-center gap-2 pb-1">
          <RouterLink
            v-if="mode === 'image' && canUseBatchImage && !auth.isSimpleMode"
            to="/batch-image"
            class="studio-action is-tinted"
          >
            {{ t('studio.batchImage') }}
          </RouterLink>
          <RouterLink to="/api-docs" class="studio-action">
            {{ t('studio.apiDocs') }}
          </RouterLink>
        </div>
      </div>
      <StudioCanvas v-if="mode === 'canvas'" :owner="auth.user.id" />
      <StudioChat v-else :key="mode" :owner="auth.user.id" :mode="mode" />
    </main>
  </AppLayout>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { onMounted } from 'vue'
import { useAuthStore } from '@/stores/auth'
import { useBatchImageAccess } from '@/composables/useBatchImageAccess'
import AppLayout from '@/components/layout/AppLayout.vue'
import StudioCanvas from '@/components/studio/StudioCanvas.vue'
import StudioChat from '@/components/studio/StudioChat.vue'
const tabs = ['image', 'video', 'canvas'] as const
defineProps<{ mode: (typeof tabs)[number] }>()
const auth = useAuthStore(),
  { t } = useI18n(),
  { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()
onMounted(() => void refreshBatchImageAccess())
</script>
<style scoped>
.studio-action {
  @apply inline-flex items-center rounded-xl border border-primary-200 bg-white px-4 py-1.5 text-sm font-semibold text-primary-700 shadow-sm transition hover:-translate-y-px hover:shadow-md dark:border-primary-800 dark:bg-dark-800 dark:text-primary-300;
}
.studio-action.is-tinted {
  @apply bg-primary-50 dark:bg-primary-900/30;
}
</style>
