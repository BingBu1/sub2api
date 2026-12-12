<template>
  <BaseDialog
    :show="!!announcement"
    :title="announcement?.title ?? ''"
    :z-index="zIndex"
    :show-close-button="closable"
    :close-on-escape="closable"
    :close-on-click-outside="closable"
    content-class="[overflow-wrap:anywhere]"
    @close="emit('close')"
  >
    <template v-if="announcement">
      <div class="mb-4 flex flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-dark-400">
        <span class="inline-flex items-center gap-1 rounded-md bg-primary-50 px-2 py-1 font-medium text-primary-700 dark:bg-primary-900/40 dark:text-primary-300">
          <Icon name="bell" size="sm" />
          {{ t('announcements.title') }}
        </span>
        <time :datetime="announcement.created_at">{{ formatRelativeWithDateTime(announcement.created_at) }}</time>
        <span v-if="!announcement.read_at" class="ml-auto text-primary-600 dark:text-primary-400">{{ t('announcements.unread') }}</span>
        <span v-else class="ml-auto">{{ t('announcements.read') }}</span>
      </div>
      <AnnouncementContent :content="announcement.content" />
    </template>
    <template #footer><slot /></template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AnnouncementContent from './AnnouncementContent.vue'
import BaseDialog from './BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatRelativeWithDateTime } from '@/utils/format'
import type { UserAnnouncement } from '@/types'

defineProps<{
  announcement: Pick<UserAnnouncement, 'title' | 'content' | 'created_at' | 'read_at'> | null
  closable: boolean
  zIndex: number
}>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
</script>
