<template>
  <div class="mb-1">
    <RouterLink
      to="/chat"
      class="sidebar-link mb-1"
      active-class="sidebar-link-active"
      :title="t('studio.textChat')"
      :aria-label="t('studio.textChat')"
      @click="emit('navigate', '/chat')"
    >
      <Icon name="chat" size="md" /><span v-if="!collapsed" class="sidebar-label">{{ t('studio.textChat') }}</span>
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
      <Icon :name="item.icon" size="md" />
      <span v-if="!collapsed" class="sidebar-label">{{ t(`studio.${item.mode}`) }}</span>
    </RouterLink>
    <hr v-if="!hideDivider" class="mx-2 my-3 border-0 border-t border-gray-300 dark:border-dark-600" />
  </div>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
defineProps<{ collapsed: boolean; hideDivider?: boolean }>()
const emit = defineEmits<{ navigate: [path: string] }>()
const { t } = useI18n()
const items = [
  { mode: 'image', icon: 'chat' },
  { mode: 'video', icon: 'play' },
  { mode: 'canvas', icon: 'grid' }
] as const
</script>
