<template>
  <AppLayout>
    <div class="mx-auto flex h-[calc(100dvh-6rem-1px)] min-h-[25rem] flex-col gap-3 md:h-[calc(100dvh-7rem-1px)] md:gap-4 lg:h-[calc(100dvh-8rem-1px)] max-w-5xl">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="inline-flex rounded-xl bg-gray-100 p-1 dark:bg-dark-800" role="group" :aria-label="t('supportTickets.columns.status')">
          <button
            v-for="option in statusOptions"
            :key="option.value"
            type="button"
            class="rounded-lg px-3 py-1.5 text-sm font-medium transition"
            :class="status === option.value
              ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-600 dark:text-white'
              : 'text-gray-500 hover:text-gray-900 dark:text-gray-400 dark:hover:text-white'"
            :aria-pressed="status === option.value"
            data-testid="ticket-filter"
            @click="setStatus(option.value)"
          >
            {{ option.label }}
          </button>
        </div>
        <div class="flex items-center gap-2">
          <button type="button" class="btn btn-secondary" :disabled="loading" :title="t('supportTickets.refresh')" :aria-label="t('supportTickets.refresh')" @click="load">
            <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
          </button>
        </div>
      </div>
      <p v-if="summary" class="text-xs text-gray-500 dark:text-gray-400" data-testid="ticket-open-count">
        {{ t('supportTickets.form.openCount', { count: summary.open_count, max: summary.max_open }) }}
      </p>

      <div :key="`${status}:${page}`" class="-mx-1 min-h-0 flex-1 space-y-4 overflow-y-auto overscroll-contain px-1 py-1">
        <div v-if="loading && !tickets.length" class="space-y-3" aria-busy="true">
          <div v-for="index in 3" :key="index" class="card h-20 animate-pulse"></div>
        </div>
        <p v-else-if="loadError" class="card p-6 text-sm text-red-600 dark:text-red-400">{{ loadError }}</p>
        <div v-else-if="!tickets.length" class="card" data-testid="ticket-empty">
          <EmptyState :title="t('supportTickets.empty')" :description="t('supportTickets.emptyHint')" />
        </div>
        <ul v-else class="space-y-3">
          <li v-for="ticket in tickets" :key="ticket.id">
            <router-link
              :to="`/support-tickets/${ticket.id}`"
              class="card block p-4 transition hover:ring-2 hover:ring-primary-200 dark:hover:ring-primary-800"
              data-testid="ticket-row"
            >
              <div class="flex items-start justify-between gap-3">
                <div class="min-w-0">
                  <div class="flex items-center gap-2">
                    <span
                      v-if="ticket.user_unread"
                      class="h-2 w-2 shrink-0 rounded-full bg-red-500"
                      :title="t('supportTickets.unread')"
                      data-testid="ticket-unread"
                    ></span>
                    <span class="truncate font-medium text-gray-900 dark:text-white">{{ ticket.title }}</span>
                  </div>
                  <div class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-gray-500 dark:text-gray-400">
                    <span>#{{ ticket.id }}</span>
                    <span v-if="ticket.category" class="rounded-md bg-gray-100 px-1.5 py-0.5 dark:bg-dark-700">{{ categoryLabel(ticket.category) }}</span>
                    <span>{{ t('supportTickets.messageCount', { count: ticket.message_count }) }}</span>
                    <span>{{ formatRelativeTime(ticket.last_message_at) }}</span>
                    <span v-if="ticket.user_unread" class="font-medium text-red-600 dark:text-red-400">{{ t('supportTickets.unread') }}</span>
                  </div>
                </div>
                <TicketStatusBadge :status="ticket.status" />
              </div>
            </router-link>
          </li>
        </ul>

        <Pagination
          v-if="total > pageSize"
          :page="page"
          :total="total"
          :page-size="pageSize"
          :show-page-size-selector="false"
          @update:page="changePage"
        />
      </div>
      <section class="card max-h-[60%] shrink-0 space-y-3 overflow-y-auto p-3 sm:p-5" aria-labelledby="new-support-conversation">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <h2 id="new-support-conversation" class="font-semibold text-gray-900 dark:text-white">{{ t('supportTickets.newTicket') }}</h2>
          <label v-if="categories.length" class="flex items-center gap-2 text-sm text-gray-600 dark:text-gray-300">
            {{ t('supportTickets.form.category') }}
            <select v-model="category" class="input w-auto" :disabled="sending" data-testid="ticket-start-category">
              <option v-for="name in categories" :key="name" :value="name">{{ categoryLabel(name) }}</option>
            </select>
          </label>
        </div>
        <p v-if="summary?.notice" class="whitespace-pre-line text-sm text-gray-600 dark:text-gray-300">{{ summary.notice }}</p>
        <p v-if="limitReached" class="text-sm text-amber-700 dark:text-amber-400" role="status">
          {{ t('supportTickets.form.openLimitReached', { max: summary?.max_open }) }}
        </p>
        <TicketReplyBox
          v-model="draft"
          :placeholder="t('supportTickets.form.firstMessagePlaceholder')"
          :sending="sending"
          :send-disabled="!summary || limitReached"
          @submit="startConversation"
        />
      </section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import Pagination from '@/components/common/Pagination.vue'
import Icon from '@/components/icons/Icon.vue'
import TicketReplyBox from '@/features/support-tickets/TicketReplyBox.vue'
import TicketStatusBadge from '@/features/support-tickets/TicketStatusBadge.vue'
import { useSupportTicketUpdates } from '@/features/support-tickets/useSupportTicketUpdates'
import { supportTicketErrorMessage, userSupportCategoryLabel } from '@/features/support-tickets/supportTickets'
import {
  createTicket,
  getMySummary,
  listMyTickets,
  SUPPORT_TICKET_TITLE_MAX,
  type SupportTicket,
  type SupportTicketStatusFilter,
  type SupportTicketUserSummary,
} from '@/api/supportTickets'
import { useAppStore } from '@/stores/app'
import { useSupportTicketStore } from '@/stores/supportTickets'
import { formatRelativeTime } from '@/utils/format'

const { t } = useI18n()
const router = useRouter()
const appStore = useAppStore()
const ticketStore = useSupportTicketStore()

const pageSize = 20
const status = ref<SupportTicketStatusFilter>('')
const page = ref(1)
const total = ref(0)
const tickets = ref<SupportTicket[]>([])
const summary = ref<SupportTicketUserSummary | null>(null)
const loading = ref(false)
let loadGeneration = 0
let reading = false
let refreshPending = false
const loadError = ref('')
const draft = ref('')
const category = ref('')
const sending = ref(false)
const categories = computed(() => summary.value?.categories ?? [])
const limitReached = computed(() => !!summary.value && summary.value.open_count >= summary.value.max_open)

watch(categories, (names) => {
  if (names.includes(category.value)) return
  category.value = names.find(name => name === '使用问题')
    ?? names.find(name => /^API 使用问题$/i.test(name))
    ?? names[0]
    ?? ''
})

function categoryLabel(name: string) {
  return userSupportCategoryLabel(name, t('supportTickets.form.usageCategory'))
}

const statusOptions = computed<Array<{ value: SupportTicketStatusFilter; label: string }>>(() => [
  { value: '', label: t('supportTickets.filters.all') },
  { value: 'open', label: t('supportTickets.filters.open') },
  { value: 'closed', label: t('supportTickets.status.closed') },
])

async function load() {
  return loadTickets(false)
}

async function loadTickets(quiet: boolean) {
  if (quiet && reading) {
    refreshPending = true
    return
  }
  refreshPending = false
  reading = true
  const generation = ++loadGeneration
  if (!quiet) loading.value = true
  if (!quiet) loadError.value = ''
  try {
    const [list, mine] = await Promise.all([
      listMyTickets({ status: status.value, page: page.value, page_size: pageSize }),
      getMySummary(),
    ])
    if (generation !== loadGeneration) return
    loadError.value = ''
    tickets.value = list.items
    total.value = list.total
    summary.value = mine
    ticketStore.setUserUnread(mine.unread_count)
  } catch (err) {
    if (!quiet && generation === loadGeneration) loadError.value = supportTicketErrorMessage(err, t, 'supportTickets.loadFailed')
  } finally {
    if (generation === loadGeneration) {
      loading.value = false
      reading = false
      if (refreshPending) void loadTickets(true)
    }
  }
}

function setStatus(value: SupportTicketStatusFilter) {
  if (status.value === value) return
  status.value = value
  page.value = 1
  load()
}

function changePage(value: number) {
  page.value = value
  load()
}

async function startConversation(body: string) {
  if (sending.value || !summary.value || limitReached.value) return
  sending.value = true
  try {
    const firstLine = body.split(/\r?\n/, 1)[0].replace(/\s+/g, ' ').trim()
    const title = [...firstLine].slice(0, SUPPORT_TICKET_TITLE_MAX).join('') || t('supportTickets.newTicket')
    const detail = await createTicket({ category: category.value, title, body })
    draft.value = ''
    await router.push(`/support-tickets/${detail.ticket.id}`)
  } catch (err) {
    appStore.showError(supportTicketErrorMessage(err, t))
  } finally {
    sending.value = false
  }
}

onMounted(load)
onBeforeUnmount(() => { ++loadGeneration })
useSupportTicketUpdates('user', () => { void loadTickets(true) })
</script>
