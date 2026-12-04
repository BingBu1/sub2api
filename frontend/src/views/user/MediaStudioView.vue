<template>
  <AppLayout>
    <main class="mx-auto max-w-screen-xl space-y-3" v-if="auth.user" :key="auth.user.id">
      <nav
        class="flex flex-wrap gap-1 border-b border-gray-200 dark:border-dark-700"
        :aria-label="t('studio.group')"
      >
        <RouterLink
          v-for="tab in tabs"
          :key="tab"
          :to="`/studio/${tab}`"
          class="border-b-2 border-transparent px-3 py-2.5 text-sm"
          active-class="!border-primary-500 font-semibold text-primary-600 dark:text-primary-400"
          >{{ t(`studio.${tab}`) }}</RouterLink
        >
      </nav>
      <StudioCanvas v-if="mode === 'canvas'" :owner="auth.user.id" />
      <StudioChat v-else :key="mode" :owner="auth.user.id" :mode="mode" />
    </main>
  </AppLayout>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import AppLayout from '@/components/layout/AppLayout.vue'
import StudioCanvas from '@/components/studio/StudioCanvas.vue'
import StudioChat from '@/components/studio/StudioChat.vue'
const tabs = ['canvas', 'image', 'video'] as const
defineProps<{ mode: (typeof tabs)[number] }>()
const auth = useAuthStore(),
  { t } = useI18n()
</script>
