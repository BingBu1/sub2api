<template>
  <div
    class="grid gap-4 lg:h-[calc(100dvh-8rem-1px)] lg:min-h-[28rem] lg:grid-cols-[14rem_minmax(0,1fr)] lg:grid-rows-[minmax(0,1fr)]"
  >
    <aside class="card flex min-h-0 min-w-0 flex-col gap-3 p-3" :aria-label="t('studio.history')">
      <button class="btn btn-primary" :disabled="busy" @click="startNew">＋ {{ t('studio.newChat') }}</button>
      <h2 class="text-xs font-semibold text-gray-500">{{ t('studio.history') }}</h2>
      <ul class="max-h-40 space-y-1 overflow-y-auto lg:max-h-none">
        <li
          v-for="item in history"
          :key="item.id"
          class="flex items-center rounded-lg"
          :class="item.id === active ? 'bg-primary-50 dark:bg-primary-900/30' : ''"
        >
          <button
            class="min-w-0 flex-1 truncate p-2 text-left text-sm"
            :title="item.title"
            :disabled="busy"
            @click="selectThread(item.id)"
          >
            {{ item.title }}
          </button>
          <button
            class="p-2 text-gray-500"
            :disabled="busy"
            :aria-label="`${t('studio.deleteChat')} · ${item.title}`"
            @click="deleting = item.id"
          >
            <Icon name="trash" size="sm" />
          </button>
        </li>
      </ul>
      <p class="mt-auto text-xs text-gray-500">{{ t('studio.device') }}</p>
    </aside>
    <section class="card flex min-h-0 min-w-0 flex-col gap-4 p-4 sm:p-6">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <h1 class="text-xl font-semibold">{{ t('studio.textChat') }}</h1>
        <ChatSupport />
      </header>
      <div
        ref="transcript"
        class="min-h-32 max-h-[50dvh] flex-1 lg:min-h-0 lg:max-h-none space-y-4 overflow-y-auto"
        @scroll="trackScroll"
      >
        <div
          v-if="!visible.length"
          class="grid h-full min-h-32 place-content-center lg:min-h-0 justify-items-center gap-3"
        >
          <Icon name="chat" size="lg" />
          <h2 class="text-xl font-semibold">{{ t('studio.start') }}</h2>
        </div>
        <article v-for="item in visible" :key="item.id" class="space-y-3">
          <div class="ml-auto w-fit max-w-[92%] rounded-xl bg-primary-50 px-4 py-3 dark:bg-primary-900/30">
            <p class="text-xs text-gray-500">{{ t('studio.me') }}</p>
            <p class="whitespace-pre-wrap break-words">{{ item.prompt }}</p>
          </div>
          <div>
            <p class="mb-1 text-xs text-gray-500">{{ t('studio.assistant') }} · {{ item.model }}</p>
            <p class="whitespace-pre-wrap break-words">{{ item.answer }}</p>
            <p v-if="!item.complete" role="status" class="text-sm text-gray-500">
              {{ t(inFlight === item.id ? 'studio.replying' : 'studio.unfinished') }}
            </p>
          </div>
        </article>
      </div>
      <form
        class="mt-auto space-y-3 border-t border-gray-200 pt-4 dark:border-dark-700"
        @submit.prevent="send"
      >
        <div class="grid gap-2 sm:grid-cols-2">
          <label class="min-w-0 text-sm"
            >{{ t('studio.key')
            }}<select v-model="keyId" class="input mt-1 w-full" :disabled="busy">
              <option v-for="k in keys" :key="k.id" :value="k.id">{{ k.name }}</option>
            </select></label
          >
          <label class="min-w-0 text-sm"
            >{{ t('studio.model') }}
            <select
              v-if="!manual"
              v-model="model"
              class="input mt-1 w-full"
              :disabled="busy || fetchingModels || !models.length"
            >
              <option v-if="!models.length" value="">
                {{ t(fetchingModels ? 'studio.loading' : 'studio.modelHint') }}
              </option>
              <option v-for="id in models" :key="id" :value="id">{{ id }}</option>
            </select>
            <input
              v-else
              v-model="model"
              class="input mt-1 w-full"
              :disabled="busy"
              :placeholder="t('studio.modelHint')"
            />
          </label>
        </div>
        <button
          v-if="selected && !fetchingModels && models.length"
          type="button"
          class="ml-auto block text-xs text-primary-600 underline dark:text-primary-400"
          :disabled="busy"
          @click="toggleModelEntry"
        >
          {{ t(manual ? 'studio.modelList' : 'studio.manualModel') }}
        </button>
        <p v-if="modelWarning" class="text-sm text-gray-500">{{ t('studio.modelListError') }}</p>
        <p v-if="keysLoaded && !keys.length">
          {{ t('studio.noKey') }}
          <RouterLink class="text-primary-600 underline" to="/keys">{{ t('studio.manageKeys') }}</RouterLink>
        </p>
        <textarea
          v-model="draft"
          required
          maxlength="32000"
          rows="3"
          class="input w-full"
          :aria-label="t('studio.ask')"
          :placeholder="t('studio.ask')"
          @keydown.ctrl.enter.prevent="send"
          @keydown.meta.enter.prevent="send"
        />
        <p v-if="error" role="alert" class="text-sm text-red-600">{{ error }}</p>
        <div class="flex items-center justify-between gap-3">
          <span class="text-xs text-gray-500">{{ t('studio.billing') }}</span
          ><button v-if="busy" type="button" class="btn btn-secondary" @click="controller?.abort()">
            {{ t('studio.stopText') }}</button
          ><button
            v-else
            class="btn btn-primary"
            :disabled="!ready || !selected || !model.trim() || !draft.trim()"
          >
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
