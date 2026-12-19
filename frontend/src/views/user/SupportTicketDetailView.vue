<template>
  <AppLayout>
    <div class="mx-auto flex h-[calc(100dvh-6rem-1px)] min-h-[25rem] flex-col gap-3 md:h-[calc(100dvh-7rem-1px)] md:gap-4 lg:h-[calc(100dvh-8rem-1px)] max-w-4xl">
      <router-link
        to="/support-tickets"
        class="inline-flex self-start items-center gap-1 text-sm text-gray-500 hover:text-gray-900 dark:text-gray-400 dark:hover:text-white"
      >
        <Icon name="arrowLeft" size="sm" />
        {{ t('supportTickets.detail.back') }}
      </router-link>

      <div v-if="loading && !detail" class="card h-64 animate-pulse" aria-busy="true"></div>
      <p v-else-if="loadError" class="card p-6 text-sm text-red-600 dark:text-red-400" data-testid="ticket-load-error">{{ loadError }}</p>
      <template v-else-if="detail">
        <div class="card p-3 sm:p-5">
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div class="min-w-0">
              <h2 class="break-words text-lg font-semibold text-gray-900 dark:text-white" data-testid="ticket-title">{{ detail.ticket.title }}</h2>
              <p class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-gray-500 dark:text-gray-400">
                <span>{{ t('supportTickets.detail.number', { id: detail.ticket.id }) }}</span>
                <span v-if="detail.ticket.category" class="rounded-md bg-gray-100 px-1.5 py-0.5 dark:bg-dark-700">{{ userSupportCategoryLabel(detail.ticket.category, t('supportTickets.form.usageCategory')) }}</span>
                <span>{{ t('supportTickets.detail.createdAt', { time: formatDateTimeToMinute(detail.ticket.created_at) }) }}</span>
              </p>
            </div>
            <div class="flex items-center gap-2">
              <TicketStatusBadge :status="detail.ticket.status" />
              <button
                v-if="!closed"
                type="button"
                class="btn btn-secondary btn-sm"
                :disabled="busy"
                data-testid="ticket-close"
                @click="confirmClose = true"
              >
                {{ t('supportTickets.detail.close') }}
              </button>
            </div>
          </div>
        </div>

        <div class="card min-h-0 flex-1 p-2 sm:p-4">
          <TicketConversation class="h-full !max-h-none" :key="ticketId" :messages="detail.messages" viewer="user" />
        </div>

        <div v-if="closed" class="card flex flex-wrap items-center justify-between gap-3 p-5 text-sm text-gray-600 dark:text-gray-300" data-testid="ticket-closed">
          <span>
            {{ detail.ticket.closed_by_role === 'admin' ? t('supportTickets.detail.closedBySupport') : t('supportTickets.detail.closedByYou') }}
            {{ t('supportTickets.detail.closedHintUser') }}
          </span>
          <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" data-testid="ticket-reopen" @click="reopen">
            {{ t('supportTickets.detail.reopen') }}
          </button>
        </div>
        <div v-else class="card max-h-[50%] shrink-0 overflow-y-auto p-3 sm:p-5">
          <TicketReplyBox v-model="reply" :placeholder="t('supportTickets.detail.replyPlaceholder')" :sending="busy" @submit="send" />
        </div>
        <p class="text-center text-xs text-gray-400">{{ t('supportTickets.detail.autoRefresh') }}</p>
      </template>
    </div>

    <ConfirmDialog
      :show="confirmClose"
      :title="t('supportTickets.detail.close')"
      :message="t('supportTickets.detail.closeConfirm')"
      :confirm-text="t('supportTickets.detail.close')"
      danger
      @confirm="close"
      @cancel="confirmClose = false"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import TicketConversation from '@/features/support-tickets/TicketConversation.vue'
import TicketReplyBox from '@/features/support-tickets/TicketReplyBox.vue'
import TicketStatusBadge from '@/features/support-tickets/TicketStatusBadge.vue'
import { useSupportTicketUpdates } from '@/features/support-tickets/useSupportTicketUpdates'
import { supportTicketErrorMessage, userSupportCategoryLabel } from '@/features/support-tickets/supportTickets'
import { closeMyTicket, getMyTicket, reopenMyTicket, replyMyTicket, type SupportTicketDetail } from '@/api/supportTickets'
import { useAppStore } from '@/stores/app'
import { useSupportTicketStore } from '@/stores/supportTickets'
import { extractApiErrorCode } from '@/utils/apiError'
import { formatDateTimeToMinute } from '@/utils/format'

const { t } = useI18n()
const route = useRoute()
const appStore = useAppStore()
const ticketStore = useSupportTicketStore()

const detail = ref<SupportTicketDetail | null>(null)
const loading = ref(false)
const loadError = ref('')
const busy = ref(false)
const reply = ref('')
const confirmClose = ref(false)
let loadGeneration = 0
let reading = false
let refreshPending = false

const ticketId = computed(() => Number(route.params.id))
const closed = computed(() => detail.value?.ticket.status === 'closed')

/** quiet reloads (polling) keep the page as it is when they fail. */
async function load(quiet = false) {
  if (quiet && (busy.value || reading)) {
    refreshPending = true
    return
  }
  refreshPending = false
  reading = true
  const generation = ++loadGeneration
  const id = ticketId.value
  if (!quiet) {
    loading.value = true
    loadError.value = ''
  }
  try {
    const next = await getMyTicket(id)
    if (generation !== loadGeneration || id !== ticketId.value || busy.value) return
    const changed = next.ticket.message_count !== detail.value?.ticket.message_count || next.ticket.status !== detail.value?.ticket.status
    detail.value = next
    loadError.value = ''
    if (!quiet || changed) void ticketStore.refresh(true)
  } catch (err) {
    if (generation !== loadGeneration) return
    const code = extractApiErrorCode(err)
    if (!quiet || code === 'SUPPORT_TICKET_NOT_FOUND' || code === 'SUPPORT_TICKET_DISABLED') {
      detail.value = null
      loadError.value = supportTicketErrorMessage(err, t, 'supportTickets.loadFailed')
    }
  } finally {
    if (generation === loadGeneration) {
      loading.value = false
      reading = false
      flushRefresh()
    }
  }
}

function flushRefresh() {
  if (refreshPending && !busy.value && !reading) void load(true)
}

async function run(action: () => Promise<SupportTicketDetail>, successKey: string) {
  const id = ticketId.value
  ++loadGeneration
  reading = false
  busy.value = true
  try {
    const next = await action()
    if (id !== ticketId.value) return false
    detail.value = next
    appStore.showSuccess(t(successKey))
    ticketStore.refresh(true)
    return true
  } catch (err) {
    appStore.showError(supportTicketErrorMessage(err, t))
    return false
  } finally {
    busy.value = false
    flushRefresh()
  }
}

async function send(body: string) {
  if (await run(() => replyMyTicket(ticketId.value, body), 'supportTickets.detail.sent')) reply.value = ''
}

async function close() {
  confirmClose.value = false
  await run(() => closeMyTicket(ticketId.value), 'supportTickets.detail.closed')
}

function reopen() {
  return run(() => reopenMyTicket(ticketId.value), 'supportTickets.detail.reopened')
}

watch(ticketId, () => {
  detail.value = null
  reply.value = ''
  void load()
})

onMounted(() => void load())
onBeforeUnmount(() => {
  ++loadGeneration
  refreshPending = false
})
useSupportTicketUpdates('user', () => { void load(true) })
</script>
