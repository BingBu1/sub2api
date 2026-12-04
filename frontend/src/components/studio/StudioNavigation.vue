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
      <Icon name="chat" size="md" /><span v-if="!collapsed" class="sidebar-label">{{
        t('studio.textChat')
      }}</span>
    </RouterLink>
    <button
      class="sidebar-link w-full"
      :class="{ 'sidebar-link-collapsed': collapsed }"
      :title="t('studio.group')"
      :aria-expanded="!collapsed && open"
      @click="toggle"
    >
      <Icon name="cube" size="md" /><span
        v-if="!collapsed"
        class="sidebar-label flex flex-1 items-center justify-between"
        >{{ t('studio.group') }}<Icon :name="open ? 'chevronUp' : 'chevronDown'" size="sm"
      /></span>
    </button>
    <div v-if="open && !collapsed" class="ml-4 border-l border-gray-200 pl-2 dark:border-dark-600">
      <RouterLink
        v-for="item in items"
        :key="item.mode"
        :to="`/studio/${item.mode}`"
        class="sidebar-link py-1.5 text-sm"
        active-class="sidebar-link-active"
        @click="emit('navigate', `/studio/${item.mode}`)"
        ><Icon :name="item.icon" size="sm" />{{ t(`studio.${item.mode}`) }}</RouterLink
      >
    </div>
    <hr v-if="!hideDivider" class="mx-2 my-3 border-0 border-t border-gray-300 dark:border-dark-600" />
  </div>
</template>
<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import Icon from '@/components/icons/Icon.vue'
const props = defineProps<{ collapsed: boolean; hideDivider?: boolean }>()
const emit = defineEmits<{ navigate: [path: string] }>()
const { t } = useI18n()
const route = useRoute(),
  router = useRouter()
const items = [
  { mode: 'canvas', icon: 'grid' },
  { mode: 'image', icon: 'chat' },
  { mode: 'video', icon: 'play' }
] as const
const open = ref(route.path.startsWith('/studio/'))
watch(
  () => route.path,
  (path) => {
    if (path.startsWith('/studio/')) open.value = true
  }
)
function toggle() {
  if (props.collapsed) {
    void router.push('/studio/canvas')
    emit('navigate', '/studio/canvas')
  } else open.value = !open.value
}
</script>
