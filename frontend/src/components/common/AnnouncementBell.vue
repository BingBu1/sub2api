<template>
  <button
    type="button"
    class="relative flex h-9 w-9 items-center justify-center rounded-lg text-gray-600 transition-colors hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-dark-800"
    :aria-label="t('announcements.title')"
    @click="isModalOpen = true"
  >
    <Icon name="bell" size="md" />
    <span v-if="unreadCount" class="absolute right-1 top-1 h-2 w-2 rounded-full bg-red-500" />
  </button>

  <BaseDialog
    :show="isModalOpen"
    :title="t('announcements.title')"
    :z-index="100"
    close-on-click-outside
    @close="isModalOpen = false"
  >
    <div v-if="loading" class="flex justify-center py-12">
      <Icon name="refresh" size="lg" class="animate-spin text-primary-500" />
    </div>
    <template v-else-if="announcements.length">
      <div v-if="unreadCount" class="mb-2 flex items-center justify-between text-sm">
        <span class="text-gray-500 dark:text-dark-400">{{ t('announcements.newCount', { count: unreadCount }) }}</span>
        <button type="button" class="btn btn-secondary btn-sm" @click="markAllAsRead">
          {{ t('announcements.markAllRead') }}
        </button>
      </div>
      <div class="divide-y divide-gray-100 dark:divide-dark-700">
        <button
          v-for="item in announcements"
          :key="item.id"
          type="button"
          class="group relative flex w-full items-center gap-3 py-3 text-left"
          @click="openDetail(item)"
        >
          <span class="min-w-0 flex-1">
            <span class="block truncate text-sm font-medium text-gray-900 group-hover:text-primary-600 dark:text-white dark:group-hover:text-primary-400">{{ item.title }}</span>
            <time class="mt-1 block text-xs text-gray-500 dark:text-dark-400" :datetime="item.created_at">{{ formatRelativeTime(item.created_at) }}</time>
          </span>
          <span v-if="!item.read_at" class="badge badge-primary">{{ t('announcements.unread') }}</span>
          <Icon name="chevronRight" size="sm" class="text-gray-400" />
        </button>
      </div>
    </template>
    <div v-else class="py-12 text-center text-gray-500 dark:text-dark-400">
      <Icon name="inbox" size="xl" class="mx-auto mb-3" />
      <p class="text-sm">{{ t('announcements.empty') }}</p>
      <p class="mt-1 text-xs">{{ t('announcements.emptyDescription') }}</p>
    </div>
  </BaseDialog>

  <AnnouncementDialog :announcement="selectedAnnouncement" :z-index="110" closable @close="closeDetail">
    <button type="button" class="btn btn-secondary" @click="closeDetail">{{ t('common.close') }}</button>
    <button
      v-if="selectedAnnouncement && !selectedAnnouncement.read_at"
      type="button"
      class="btn btn-primary"
      @click="markAsReadAndClose(selectedAnnouncement.id)"
    >
      {{ t('announcements.markRead') }}
    </button>
  </AnnouncementDialog>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { storeToRefs } from 'pinia'
import { useAppStore } from '@/stores/app'
import { useAnnouncementStore } from '@/stores/announcements'
import { formatRelativeTime } from '@/utils/format'
import type { UserAnnouncement } from '@/types'
import Icon from '@/components/icons/Icon.vue'
import AnnouncementDialog from './AnnouncementDialog.vue'
import BaseDialog from './BaseDialog.vue'

const { t } = useI18n()
const appStore = useAppStore()
const announcementStore = useAnnouncementStore()
const { announcements, loading, unreadCount } = storeToRefs(announcementStore)
const isModalOpen = ref(false)
const selectedAnnouncement = ref<UserAnnouncement | null>(null)

function openDetail(announcement: UserAnnouncement) {
  selectedAnnouncement.value = announcement
  if (!announcement.read_at) markAsRead(announcement.id)
}

function closeDetail() {
  selectedAnnouncement.value = null
}

async function markAsRead(id: number) {
  try {
    const marked = await announcementStore.markAsRead(id)
    if (!marked) appStore.showError(t('common.unknownError'))
    return marked
  } catch (err: any) {
    appStore.showError(err?.message || t('common.unknownError'))
    return false
  }
}

async function markAsReadAndClose(id: number) {
  if (!await markAsRead(id)) return
  appStore.showSuccess(t('announcements.markedAsRead'))
  closeDetail()
}

async function markAllAsRead() {
  try {
    await announcementStore.markAllAsRead()
    appStore.showSuccess(t('announcements.allMarkedAsRead'))
  } catch (err: any) {
    appStore.showError(err?.message || t('common.unknownError'))
  }
}
</script>
