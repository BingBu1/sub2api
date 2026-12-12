<template>
  <AnnouncementDialog
    :announcement="displayedAnnouncement"
    :closable="preview"
    :z-index="120"
    @close="handleDismiss"
  >
    <button type="button" class="btn btn-primary" data-testid="announcement-popup-dismiss" @click="handleDismiss">
      <Icon v-if="!preview" name="check" size="sm" />
      {{ preview ? t('common.close') : t('announcements.markRead') }}
    </button>
  </AnnouncementDialog>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAnnouncementStore } from '@/stores/announcements'
import type { Announcement } from '@/types'
import AnnouncementDialog from './AnnouncementDialog.vue'
import Icon from '@/components/icons/Icon.vue'

const props = withDefaults(defineProps<{
  announcement?: Pick<Announcement, 'title' | 'content' | 'created_at'> | null
  preview?: boolean
}>(), { announcement: null, preview: false })
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const announcementStore = useAnnouncementStore()
const displayedAnnouncement = computed(() => (
  props.preview ? props.announcement : announcementStore.currentPopup
))

function handleDismiss() {
  if (props.preview) emit('close')
  else announcementStore.dismissPopup()
}
</script>
