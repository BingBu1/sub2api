<template>
  <div
    class="text-chat grid gap-4 lg:h-[calc(100dvh-8rem-1px)] lg:min-h-[32rem] lg:grid-cols-[17rem_minmax(0,1fr)] lg:grid-rows-[minmax(0,1fr)]"
  >
    <aside class="chat-card flex min-h-0 min-w-0 flex-col gap-3 p-4" :aria-label="t('studio.history')">
      <div class="flex items-start justify-between gap-2">
        <div class="min-w-0">
          <p class="chat-eyebrow">ZIP CHAT</p>
          <h2 class="text-xl font-bold">{{ t('studio.history') }}</h2>
        </div>
        <button class="chat-chip" :disabled="busy" @click="startNew">
          <Icon name="plus" size="xs" />{{ t('studio.newChat') }}
        </button>
      </div>
      <ul class="max-h-48 space-y-1.5 overflow-y-auto lg:max-h-none lg:flex-1">
        <li v-if="!history.some((h) => h.id === active)">
          <div class="chat-session is-active" aria-current="true">
            <p class="truncate text-sm font-semibold">{{ t('studio.newChatName') }}</p>
            <p class="mt-0.5 truncate text-xs opacity-75">{{ t('studio.newChatHint') }}</p>
          </div>
        </li>
        <li
          v-for="item in history"
          :key="item.id"
          class="chat-session group flex items-center !p-0"
          :class="{ 'is-active': item.id === active }"
        >
          <button
            class="min-w-0 flex-1 truncate px-3 py-2.5 text-left text-sm"
            :class="item.id === active ? 'font-semibold' : ''"
            :title="item.title"
            :disabled="busy"
            :aria-current="item.id === active ? 'true' : undefined"
            @click="selectThread(item.id)"
          >
            {{ item.title }}
          </button>
          <button
            class="history-delete p-2 opacity-60 hover:opacity-100"
            :disabled="busy"
            :aria-label="`${t('studio.deleteChat')} · ${item.title}`"
            @click="deleting = item.id"
          >
            <Icon name="trash" size="sm" />
          </button>
        </li>
        <li v-if="!history.length" class="px-1 text-sm text-gray-500">{{ t('studio.noChats') }}</li>
      </ul>
      <div class="mt-auto space-y-2 border-t border-gray-100 pt-3 dark:border-dark-700">
        <ChatSupport />
        <p class="text-xs text-gray-500">{{ t('studio.device') }}</p>
      </div>
    </aside>

    <section class="flex min-h-0 min-w-0 flex-col gap-3">
      <header class="chat-card flex flex-wrap items-center justify-between gap-3 px-5 py-3">
        <div class="min-w-0">
          <p class="chat-eyebrow">{{ t('studio.currentChat') }}</p>
          <h1 class="truncate text-lg font-bold">
            {{ history.find((h) => h.id === active)?.title || t('studio.newChatName') }}
          </h1>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <span v-if="selected" class="chat-pill" :title="t('studio.key')">{{ selected.name }}</span>
          <span v-if="model.trim()" class="chat-pill" :title="t('studio.model')">{{ model }}</span>
        </div>
      </header>

      <div
        ref="transcript"
        class="chat-card min-h-56 max-h-[55dvh] flex-1 overflow-y-auto px-4 py-6 sm:px-8 lg:min-h-0 lg:max-h-none"
        @scroll="trackScroll"
      >
        <div
          v-if="!visible.length"
          class="grid h-full min-h-44 place-content-center justify-items-center gap-3 text-center lg:min-h-0"
        >
          <span
            class="grid h-12 w-12 place-items-center rounded-2xl bg-primary-50 text-primary-600 dark:bg-primary-900/30 dark:text-primary-400"
          >
            <Icon name="chat" size="lg" />
          </span>
          <h2 class="text-xl font-semibold">{{ t('studio.start') }}</h2>
        </div>
        <div v-else class="mx-auto max-w-3xl space-y-6">
          <article v-for="item in visible" :key="item.id" class="space-y-4">
            <div class="flex justify-end">
              <div
                class="max-w-[85%] rounded-2xl rounded-br-md bg-gray-900 px-4 py-2.5 text-white dark:bg-primary-700"
                :aria-label="t('studio.me')"
              >
                <p class="whitespace-pre-wrap break-words">{{ item.prompt }}</p>
              </div>
            </div>
            <div class="flex gap-3">
              <span
                class="mt-0.5 grid h-7 w-7 shrink-0 place-items-center rounded-full bg-primary-600 text-white"
                aria-hidden="true"
              >
                <Icon name="sparkles" size="sm" />
              </span>
              <div class="min-w-0 flex-1">
                <p class="mb-1 text-xs text-gray-500">{{ t('studio.assistant') }} · {{ item.model }}</p>
                <p class="whitespace-pre-wrap break-words leading-relaxed">{{ item.answer }}</p>
                <p
                  v-if="!item.complete"
                  role="status"
                  class="mt-1 text-sm text-gray-500"
                  :class="inFlight === item.id ? 'animate-pulse' : ''"
                >
                  {{ t(inFlight === item.id ? 'studio.replying' : 'studio.unfinished') }}
                </p>
              </div>
            </div>
          </article>
        </div>
      </div>

      <form class="chat-card space-y-3 p-4" @submit.prevent="send">
        <div class="flex flex-wrap items-end gap-3">
          <label class="chat-field">
            <span>{{ t('studio.key') }}</span>
            <select v-model="keyId" class="input" :disabled="busy">
              <option v-for="k in keys" :key="k.id" :value="k.id">{{ k.name }}</option>
            </select>
          </label>
          <label class="chat-field chat-field-wide">
            <span>{{ t('studio.model') }}</span>
            <select
              v-if="!manual"
              v-model="model"
              class="input"
              :disabled="busy || fetchingModels || !models.length"
            >
              <option v-if="!models.length" value="">
                {{ t(fetchingModels ? 'studio.loading' : 'studio.modelHint') }}
              </option>
              <option v-for="id in models" :key="id" :value="id">{{ id }}</option>
            </select>
            <input v-else v-model="model" class="input" :disabled="busy" :placeholder="t('studio.modelHint')" />
          </label>
          <button
            v-if="selected && !fetchingModels && models.length"
            type="button"
            class="pb-2 text-xs text-primary-600 underline dark:text-primary-400"
            :disabled="busy"
            @click="toggleModelEntry"
          >
            {{ t(manual ? 'studio.modelList' : 'studio.manualModel') }}
          </button>
        </div>
        <p v-if="keysLoaded && !keys.length" class="text-sm">
          {{ t('studio.noKey') }}
          <RouterLink class="text-primary-600 underline" to="/keys">{{ t('studio.manageKeys') }}</RouterLink>
        </p>
        <p v-if="modelWarning" class="text-sm text-gray-500">{{ t('studio.modelListError') }}</p>
        <textarea
          v-model="draft"
          required
          maxlength="32000"
          rows="3"
          class="chat-input"
          :aria-label="t('studio.ask')"
          :placeholder="t('studio.ask')"
          @keydown.enter.exact="!$event.isComposing && ($event.preventDefault(), send())"
          @keydown.ctrl.enter.prevent="send"
          @keydown.meta.enter.prevent="send"
        />
        <p v-if="error" role="alert" class="text-sm text-red-600">{{ error }}</p>
        <div class="flex items-center justify-between gap-3">
          <span class="min-w-0 text-xs text-gray-500">{{ t('studio.enterHint') }} · {{ t('studio.billing') }}</span>
          <button v-if="busy" type="button" class="chat-send is-stop" @click="controller?.abort()">
            {{ t('studio.stopText') }}
          </button>
          <button v-else class="chat-send" :disabled="!ready || !selected || !model.trim() || !draft.trim()">
            {{ t('studio.sendText') }}
          </button>
        </div>
      </form>
    </section>
    <ConfirmDialog
      :show="!!deleting"
      :title="t('studio.deleteChat')"
      :message="t('studio.deleteHint')"
      :confirm-text="t('common.delete')"
      :cancel-text="t('common.cancel')"
      danger
      @cancel="deleting = ''"
      @confirm="deleteThread"
    />
  </div>
</template>
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import ChatSupport from './ChatSupport.vue'
import { list } from '@/api/keys'
import type { ApiKey } from '@/types'
import { listModels } from './gateway'
import { readItems, removeItems, saveItem } from './storage'
import { chatMessages, textReply, type Exchange } from './textReply'
const { owner } = defineProps<{ owner: number }>(),
  { t } = useI18n()
const records = ref<Exchange[]>([]),
  active = ref<string>(crypto.randomUUID()),
  draft = ref(''),
  deleting = ref(''),
  error = ref(''),
  ready = ref(false)
const keys = ref<ApiKey[]>([]),
  keyId = ref<number>(),
  model = ref(''),
  models = ref<string[]>([]),
  modelWarning = ref(false),
  manual = ref(false),
  fetchingModels = ref(false),
  keysLoaded = ref(false)
const selected = computed(() => keys.value.find((k) => k.id === keyId.value)),
  visible = computed(() => records.value.filter((r) => r.thread === active.value))
const history = computed(() => {
  const titles = new Map<string, string>()
  for (const row of records.value) if (!titles.has(row.thread)) titles.set(row.thread, row.prompt)
  return [...titles].reverse().map(([id, title]) => ({ id, title }))
})
const inFlight = ref(''),
  busy = computed(() => !!inFlight.value),
  transcript = ref<HTMLElement>()
let follow = true
const lifetime = new AbortController()
let controller: AbortController | undefined
const collection = 'text-exchanges'
function trackScroll() {
  const el = transcript.value
  if (el) follow = el.scrollHeight - el.scrollTop - el.clientHeight < 64
}
function scrollEnd() {
  void nextTick(() => {
    const el = transcript.value
    if (el && follow) el.scrollTop = el.scrollHeight
  })
}
function selectThread(id: string) {
  active.value = id
  draft.value = ''
  error.value = ''
  follow = true
  scrollEnd()
}
function startNew() {
  selectThread(crypto.randomUUID())
}
async function deleteThread() {
  const id = deleting.value
  if (!id || busy.value) return
  try {
    await removeItems(
      owner,
      collection,
      records.value.filter((r) => r.thread === id).map((r) => r.id)
    )
    records.value = records.value.filter((r) => r.thread !== id)
    if (active.value === id) selectThread(history.value[0]?.id || crypto.randomUUID())
  } catch {
    error.value = t('studio.storageFail')
  } finally {
    deleting.value = ''
  }
}
function toggleModelEntry() {
  manual.value = !manual.value
  if (!manual.value && !models.value.includes(model.value)) model.value = models.value[0] || ''
}
watch(selected, async (k, _, cleanup) => {
  const req = new AbortController()
  cleanup(() => req.abort())
  model.value = ''
  models.value = []
  modelWarning.value = false
  manual.value = false
  fetchingModels.value = !!k
  if (!k) return
  try {
    const ids = await listModels(k.key, req.signal)
    if (req.signal.aborted) return
    models.value = ids.filter((id) => !/image|video|imagine|seedance|embedding|rerank/i.test(id))
    manual.value = !models.value.length
    model.value = models.value[0] || ''
  } catch {
    if (!req.signal.aborted) {
      modelWarning.value = true
      manual.value = true
    }
  } finally {
    if (!req.signal.aborted) fetchingModels.value = false
  }
})
onMounted(async () => {
  try {
    records.value = await readItems<Exchange>(owner, collection)
    selectThread(history.value[0]?.id || active.value)
    ready.value = true
  } catch {
    error.value = t('studio.storageFail')
  }
  try {
    for (let page = 1; !lifetime.signal.aborted; page++) {
      const data = await list(page, 100, { status: 'active' }, { signal: lifetime.signal })
      keys.value.push(...data.items.filter((k) => k.status === 'active'))
      if (!data.items.length || page >= data.pages) break
    }
    keyId.value = keys.value[0]?.id
    keysLoaded.value = true
  } catch (e) {
    if (!lifetime.signal.aborted) error.value = e instanceof Error ? e.message : t('studio.error')
  }
})
onBeforeUnmount(() => {
  lifetime.abort()
  controller?.abort()
})
async function send() {
  const key = selected.value,
    prompt = draft.value.trim(),
    name = model.value.trim()
  if (!ready.value || busy.value || !key || !prompt || !name) return
  const request = new AbortController()
  controller = request
  const messages = chatMessages(visible.value, prompt)
  const row: Exchange = {
    id: crypto.randomUUID(),
    thread: active.value,
    prompt,
    answer: '',
    model: name,
    complete: false
  }
  inFlight.value = row.id
  error.value = ''
  try {
    await saveItem(owner, collection, row)
  } catch {
    inFlight.value = ''
    error.value = t('studio.storageFail')
    return
  }
  records.value.push(row)
  const stored = records.value[records.value.length - 1]
  draft.value = ''
  follow = true
  scrollEnd()
  let answer = '',
    complete = false,
    lastWrite = 0
  async function persistReply() {
    await saveItem(owner, collection, { ...row, answer, complete })
    Object.assign(stored, { answer, complete })
    scrollEnd()
  }
  try {
    const ended = await textReply(key.key, name, messages, request.signal, async (text) => {
      answer += text
      if (Date.now() - lastWrite >= 200) {
        await persistReply()
        lastWrite = Date.now()
      }
    })
    complete = ended && !!answer
    if (!answer) error.value = t('studio.noAnswer')
  } catch (e) {
    if (!request.signal.aborted) {
      error.value =
        e instanceof Error && 'code' in e && e.code === 'INSUFFICIENT_BALANCE'
          ? t('studio.chatInsufficientBalance')
          : e instanceof Error
            ? e.message
            : t('studio.error')
    }
  } finally {
    try {
      await persistReply()
    } catch {
      error.value = t('studio.storageFail')
    }
    inFlight.value = ''
    controller = undefined
    scrollEnd()
  }
}
</script>

<style scoped>
.chat-card {
  border: 1px solid rgb(229 231 235);
  border-radius: 1.25rem;
  background: #fff;
  box-shadow: 0 1px 3px rgb(15 23 42 / 0.04);
}
.chat-card:is(.dark *) {
  border-color: rgb(55 65 81 / 0.7);
  background: rgb(31 41 55);
}
.chat-eyebrow {
  font-size: 0.625rem;
  font-weight: 700;
  letter-spacing: 0.14em;
  text-transform: uppercase;
  color: rgb(107 114 128);
}
.chat-chip {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 0.25rem;
  border: 1px solid rgb(229 231 235);
  border-radius: 9999px;
  padding: 0.25rem 0.75rem;
  font-size: 0.75rem;
  font-weight: 600;
  transition: background-color 0.15s;
}
.chat-chip:hover:not(:disabled) {
  background: rgb(243 244 246);
}
.chat-chip:is(.dark *) {
  border-color: rgb(75 85 99);
}
.chat-chip:hover:not(:disabled):is(.dark *) {
  background: rgb(55 65 81);
}
.chat-session {
  border-radius: 0.875rem;
  padding: 0.625rem 0.75rem;
  transition: background-color 0.15s;
}
.chat-session:not(.is-active):hover {
  background: rgb(243 244 246);
}
.chat-session:not(.is-active):hover:is(.dark *) {
  background: rgb(55 65 81);
}
.chat-session.is-active {
  background: rgb(17 24 39);
  color: #fff;
  box-shadow: 0 6px 16px rgb(15 23 42 / 0.18);
}
.chat-session.is-active:is(.dark *) {
  @apply bg-primary-600;
}
.chat-pill {
  max-width: 14rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  border-radius: 9999px;
  padding: 0.25rem 0.625rem;
  font-size: 0.6875rem;
  font-weight: 600;
  @apply bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300;
}
.chat-field {
  display: grid;
  gap: 0.25rem;
  width: 100%;
  font-size: 0.75rem;
  color: rgb(107 114 128);
}
@media (min-width: 640px) {
  .chat-field {
    width: 13rem;
  }
  .chat-field-wide {
    width: 17rem;
  }
}
.chat-field .input {
  padding-top: 0.375rem;
  padding-bottom: 0.375rem;
  font-size: 0.8125rem;
  font-weight: 600;
}
.chat-input {
  display: block;
  width: 100%;
  min-height: 5rem;
  max-height: 14rem;
  resize: vertical;
  border: 1px solid rgb(229 231 235);
  border-radius: 0.875rem;
  background: rgb(249 250 251);
  padding: 0.75rem 1rem;
  font-size: 0.875rem;
  outline: none;
  transition: border-color 0.15s, background-color 0.15s;
}
.chat-input:focus {
  @apply border-primary-500 bg-white;
}
.chat-input:is(.dark *) {
  border-color: rgb(75 85 99);
  background: rgb(17 24 39);
}
.chat-send {
  flex-shrink: 0;
  border-radius: 9999px;
  padding: 0.5rem 1.25rem;
  font-size: 0.8125rem;
  font-weight: 600;
  color: #fff;
  transition: background-color 0.15s, opacity 0.15s;
  @apply bg-primary-600 hover:bg-primary-700;
}
.chat-send:disabled {
  cursor: not-allowed;
  background: rgb(107 114 128);
  opacity: 0.7;
}
.chat-send.is-stop {
  background: rgb(17 24 39);
}
@media (hover: hover) {
  .history-delete {
    opacity: 0;
  }
  .chat-session:hover .history-delete,
  .history-delete:focus-visible {
    opacity: 0.8;
  }
}
</style>
