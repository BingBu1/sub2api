<template>
  <button type="button" class="new-thread" :disabled="newDisabled" :aria-disabled="newDisabled" @click="newThread">
    <Icon name="edit" />{{ t('studio.newChat') }}
  </button>
  <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain" @scroll="cancelPress">
    <p v-if="!items.length" class="p-3 text-sm text-gray-500">{{ t('studio.noChats') }}</p>
    <section v-for="set in sections" :key="set.label">
      <h3 class="px-3 pb-1 pt-4 text-xs text-gray-500 dark:text-gray-400">{{ set.label }}</h3>
      <div v-for="item in set.items" :key="item.id" class="flex items-center">
        <button type="button" class="thread" :aria-current="active === item.id ? 'true' : undefined" :disabled="busy"
          :title="item.title" @pointerdown="press(item.id)" @pointerup="cancelPress" @pointercancel="cancelPress"
          @pointerleave="cancelPress" @contextmenu.prevent="menu = item.id" @keydown.delete.prevent="menu = item.id"
          @click="select(item.id)">{{ item.title }}</button>
        <button v-if="menu === item.id" type="button" class="min-h-11 px-3 text-sm text-red-600 dark:text-red-400"
          :disabled="busy" @click="emit('remove', item.id)">{{ t('common.delete') }}</button>
      </div>
    </section>
  </div>
  <p class="px-3 pt-3 text-xs leading-relaxed text-gray-500 dark:text-gray-400">{{ t('studio.device') }}</p>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
const props = defineProps<{ items: { id: string; title: string; at: number }[]; active: string; busy: boolean; newDisabled: boolean }>()
const emit = defineEmits<{ new: []; remove: [id: string]; select: [id: string] }>()
const { t } = useI18n()
function newThread(event: MouseEvent) {
  // Release the native modal's focus trap before focusing the composer in this tap.
  ;(event.currentTarget as HTMLElement).closest('dialog')?.close()
  emit('new')
}
const sections = computed(() => {
  const today = new Date().setHours(0, 0, 0, 0)
  const recent = [...props.items].sort((a, b) => b.at - a.at)
  return [
    { label: t('common.today'), items: recent.filter(item => item.at >= today) },
    { label: t('studio.earlier'), items: recent.filter(item => item.at < today) }
  ].filter(set => set.items.length)
})
const menu = ref('')
let timer: ReturnType<typeof setTimeout>
function cancelPress() { clearTimeout(timer) }
function press(id: string) {
  cancelPress()
  menu.value = ''
  timer = setTimeout(() => { menu.value = id }, 500)
}
function select(id: string) {
  if (menu.value === id) return
  emit('select', id)
}
onBeforeUnmount(cancelPress)
</script>

<style scoped>
.new-thread, .thread { border-radius: 12px; min-height: 46px; padding: 10px 12px; font-size: 15px; }
.new-thread { display: flex; align-items: center; gap: 8px; font-weight: 600; background: white; border: 1px solid #e5e7eb; }
.new-thread:disabled { opacity: .35; }
.new-thread:is(.dark *) { background: #1a1f29; border-color: #2b3240; }
.thread { @apply min-w-0 flex-1 select-none truncate text-left; -webkit-touch-callout: none; }
.thread[aria-current] { background: #e8edf7; font-weight: 600; }
.thread[aria-current]:is(.dark *) { background: #263452; }
</style>
