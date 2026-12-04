<template>
  <div class="flex flex-wrap items-center gap-2 text-sm">
    <template v-if="enabled && !auth.isAdmin">
      <button class="btn btn-secondary btn-sm" :disabled="loading" @click="openForm">
        <Icon name="headphones" size="sm" />{{ t('studio.support') }}
      </button>
      <RouterLink to="/support-tickets" class="text-primary-600 hover:underline">{{
        t('studio.inbox')
      }}</RouterLink>
      <CreateTicketDialog :show="show" :summary="summary" @close="show = false" @created="onCreated" />
    </template>
    <RouterLink v-else-if="enabled" class="btn btn-secondary btn-sm" to="/admin/support-tickets">{{
      t('studio.adminInbox')
    }}</RouterLink>
    <span v-else-if="app.publicSettingsLoaded" class="text-gray-500">{{ t('studio.supportOff') }}</span>
  </div>
</template>
<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore } from '@/stores'
import Icon from '@/components/icons/Icon.vue'
import CreateTicketDialog from '@/features/support-tickets/CreateTicketDialog.vue'
import { getMySummary, type SupportTicketDetail, type SupportTicketUserSummary } from '@/api/supportTickets'
import { supportTicketErrorMessage } from '@/features/support-tickets/supportTickets'
const app = useAppStore(),
  auth = useAuthStore(),
  router = useRouter(),
  { t } = useI18n()
const enabled = computed(() => app.cachedPublicSettings?.support_ticket_enabled === true)
const loading = ref(false),
  show = ref(false),
  summary = ref<SupportTicketUserSummary | null>(null)
async function openForm() {
  if (loading.value) return
  loading.value = true
  try {
    summary.value = await getMySummary()
    show.value = true
  } catch (error) {
    app.showError(supportTicketErrorMessage(error, t, 'supportTickets.loadFailed'))
  } finally {
    loading.value = false
  }
}
function onCreated(detail: SupportTicketDetail) {
  show.value = false
  void router.push(`/support-tickets/${detail.ticket.id}`)
}
</script>
