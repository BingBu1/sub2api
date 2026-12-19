<template>
  <div class="mb-1">
    <RouterLink
      to="/chat"
      class="sidebar-link mb-1"
      :class="{ 'sidebar-link-collapsed': collapsed }"
      active-class="sidebar-link-active"
      :title="t('studio.textChat')"
      :aria-label="t('studio.textChat')"
      @click="emit('navigate', '/chat')"
    >
      <span class="studio-nav-chip studio-nav-chip--chat" aria-hidden="true"><Icon name="studioChat" size="sm" :stroke-width="1.7" /></span><span v-if="!collapsed" class="sidebar-label">{{ t('studio.textChat') }}</span>
    </RouterLink>
    <RouterLink
      v-for="item in items"
      :key="item.mode"
      :to="`/studio/${item.mode}`"
      class="sidebar-link mb-1"
      :class="{ 'sidebar-link-collapsed': collapsed }"
      active-class="sidebar-link-active"
      :title="collapsed ? t(`studio.${item.mode}`) : undefined"
      :aria-label="t(`studio.${item.mode}`)"
      @click="emit('navigate', `/studio/${item.mode}`)"
    >
      <span class="studio-nav-chip" :class="`studio-nav-chip--${item.mode}`" aria-hidden="true"><Icon :name="item.icon" size="sm" :stroke-width="1.7" /></span>
      <span v-if="!collapsed" class="sidebar-label">{{ t(`studio.${item.mode}`) }}</span>
    </RouterLink>
    <hr v-if="!hideDivider" class="mx-2 my-3 border-0 border-t border-gray-300 dark:border-dark-600" />
  </div>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import './studioNavChip.css'
defineProps<{ collapsed: boolean; hideDivider?: boolean }>()
const emit = defineEmits<{ navigate: [path: string] }>()
const { t } = useI18n()
const items = [
  { mode: 'image', icon: 'studioImage' },
  { mode: 'video', icon: 'studioVideo' },
  { mode: 'canvas', icon: 'studioCanvas' }
] as const
</script>
