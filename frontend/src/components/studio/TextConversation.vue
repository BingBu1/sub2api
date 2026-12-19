<template>
  <div
    :style="mobile ? viewport : undefined"
    class="text-chat mx-auto grid max-w-7xl gap-4 lg:h-[calc(100dvh-8rem-1px)] lg:min-h-[32rem] lg:grid-cols-[17rem_minmax(0,1fr)] lg:grid-rows-[minmax(0,1fr)]"
  >
    <aside v-if="!mobile" class="chat-card flex min-h-0 min-w-0 flex-col gap-3 p-4" :aria-label="t('studio.history')">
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
      <div class="mt-auto border-t border-gray-100 pt-3 dark:border-dark-700">
        <p class="text-xs text-gray-500">{{ t('studio.device') }}</p>
      </div>
    </aside>

    <section class="flex min-h-0 min-w-0 flex-col gap-3" @dragover.prevent @drop.prevent="attach($event.dataTransfer?.files)" @paste="paste">
      <header v-if="mobile" class="mobile-bar">
        <button type="button" :aria-label="t('studio.history')" @click="panel = 'drawer'"><Icon name="chatHistory" size="lg" /></button>
        <button type="button" class="mobile-model" :aria-label="t('studio.chatSettings')" @click="panel = 'sheet'">
          <span class="flex min-w-0 items-center justify-center gap-1">
            <span class="truncate">{{ model || t('studio.chooseChatModel') }}</span>
            <Icon name="chevronDown" size="xs" class="shrink-0 text-gray-400" />
          </span>
          <small class="truncate text-[11px] font-normal text-gray-500 dark:text-gray-400">{{ group?.name || t('studio.selectModelGroup') }}</small>
        </button>
        <button type="button" class="mobile-new" :disabled="newDisabled" :aria-disabled="newDisabled"
          :aria-label="t('studio.newChat')" @click="startMobileChat"><Icon name="edit" size="lg" /></button>
      </header>
      <header v-else class="chat-card flex flex-wrap items-center justify-between gap-3 px-5 py-3">
        <div class="min-w-0">
          <p class="chat-eyebrow">{{ t('studio.currentChat') }}</p>
          <h1 class="truncate text-lg font-bold">
            {{ history.find((h) => h.id === active)?.title || t('studio.newChatName') }}
          </h1>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <span v-if="group" class="chat-pill" :title="t('studio.modelGroupLabel')">{{ group.name }}</span>
          <span v-if="model.trim()" class="chat-pill" :title="t('studio.model')">{{ model }}</span>
        </div>
      </header>

      <div
        ref="transcript"
        :class="mobile ? 'mobile-transcript' : 'chat-card min-h-56 max-h-[55dvh] flex-1 overflow-y-auto px-4 py-6 sm:px-8 lg:min-h-0 lg:max-h-none'"
        @scroll="trackScroll"
      >
        <div v-if="mobile && !visible.length" class="mobile-welcome">
          <h2 class="text-2xl font-semibold tracking-tight">{{ t('studio.chatWelcome') }}</h2>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('studio.chatWelcomeHint') }}</p>
          <div class="mt-5 flex flex-wrap justify-center gap-2">
            <button v-for="key in ['suggestPhoto', 'suggestCode', 'suggestPolish']" :key="key" type="button"
              class="min-h-11 rounded-full border border-gray-200 px-3 text-[13px] dark:border-gray-700"
              @click="suggest(t('studio.' + key))">{{ t('studio.' + key) }}</button>
          </div>
        </div>
        <div
          v-else-if="!visible.length"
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
              <div v-if="mobile" class="mobile-user" :aria-label="t('studio.me')">
                <div v-if="item.imageCount" class="flex flex-wrap justify-end gap-1.5">
                  <span v-if="item.imageCount > (photos.get(item.id)?.length || 0)" class="text-xs">{{ t('studio.imageCleared') }}</span>
                  <button v-for="(blob, i) in photos.get(item.id)" :key="i" type="button" :aria-label="t('studio.batchPreview')"
                    @click="preview = blob; panel = 'photo'">
                    <ChatPhoto :blob="blob" :alt="t('studio.attachedImage', { n: i + 1 })" />
                  </button>
                </div>
                <p v-if="item.prompt">{{ item.prompt }}</p>
              </div>
              <div v-else
                class="max-w-[85%] rounded-2xl rounded-br-md bg-gray-900 px-4 py-2.5 text-white dark:bg-primary-700"
                :aria-label="t('studio.me')"
              >
                <div v-if="item.imageCount" class="flex flex-wrap justify-end gap-2">
                  <span v-if="item.imageCount > (photos.get(item.id)?.length || 0)" class="text-xs">{{ t('studio.imageCleared') }}</span>
                  <ChatPhoto v-for="(blob, i) in photos.get(item.id)" :key="i" :blob="blob" :alt="t('studio.attachedImage', { n: i + 1 })" />
                </div>
                <p v-if="item.prompt" class="whitespace-pre-wrap break-words">{{ item.prompt }}</p>
              </div>
            </div>
            <div class="flex gap-3">
              <span v-if="!mobile"
                class="mt-0.5 grid h-7 w-7 shrink-0 place-items-center rounded-full bg-primary-600 text-white"
                aria-hidden="true"
              >
                <Icon name="sparkles" size="sm" />
              </span>
              <div class="min-w-0 flex-1">
                <p v-if="!mobile" class="mb-1 text-xs text-gray-500">{{ t('studio.assistant') }} · {{ item.model }}</p>
                <ChatAnswer :text="item.answer" :streaming="inFlight === item.id" />
                <button v-if="mobile && item.answer && inFlight !== item.id" type="button" class="grid h-11 w-11 place-items-center text-gray-500 dark:text-gray-400 -ml-3"
                  :aria-label="t('common.copy')" @click="copyAnswer(item)"><Icon :name="copied === item.id ? 'check' : 'copy'" size="sm" /></button>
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

      <form :class="mobile ? 'mobile-form' : 'chat-card space-y-3 p-4'" @submit.prevent="send">
        <div :class="mobile ? 'mobile-picker' : 'flex flex-wrap items-end gap-3'">
          <StudioGroupPicker ref="groupPicker" :class="mobile ? 'w-full' : 'chat-field'" @catalog="catalog = $event" :owner="owner" mode="chat" :disabled="busy || attaching" @select="selected = $event">
            <template v-if="mobile" #default="picker">
              <ChatMobilePanel :open="panel === 'sheet'" kind="sheet" :label="t('studio.chatSettings')" @close="panel = null">
                <h3 class="sheet-title">{{ t('studio.modelGroupLabel') }}</h3>
                <div class="sheet-options" data-chat-groups>
                  <p v-if="!picker.groups.length">{{ picker.placeholder }}</p>
                  <button v-for="option in picker.groups" :key="option.id" type="button" :aria-pressed="picker.selected === option.id"
                    :disabled="busy || attaching || picker.resolving" @click="picker.choose(option.id)">
                    {{ option.name }}<Icon v-if="picker.selected === option.id" name="check" />
                  </button>
                </div>
                <h3 class="sheet-title mt-4">{{ t('studio.model') }}</h3>
                <p v-if="picker.failure" role="alert">{{ picker.failure }}
                  <button type="button" class="min-h-11 underline" @click="picker.retry">{{ t('studio.tryAgain') }}</button>
                </p>
                <p v-if="modelWarning" role="alert">{{ t('studio.chatModelError') }}
                  <button type="button" class="min-h-11 underline" @click="modelRefresh++">{{ t('studio.tryAgain') }}</button>
                </p>
                <div class="sheet-options">
                  <p v-if="!models.length">{{ t(picker.resolving || fetchingModels ? 'studio.loading' : group ? 'studio.noChatModel' : 'studio.chooseChatModel') }}</p>
                  <button v-for="id in models" :key="id" type="button" :aria-pressed="model === id" :disabled="busy || fetchingModels"
                    @click="model = id; panel = null">{{ id }}<Icon v-if="model === id" name="check" /></button>
                </div>
              </ChatMobilePanel>
            </template>
          </StudioGroupPicker>
          <label v-if="!mobile" class="chat-field chat-field-wide">
            <span>{{ t('studio.model') }}</span>
            <select
              v-model="model"
              class="input"
              :disabled="busy || fetchingModels || !models.length"
            >
              <option v-if="!models.length" value="">
                {{ t(fetchingModels ? 'studio.loading' : group ? 'studio.noChatModel' : 'studio.chooseChatModel') }}
              </option>
              <option v-for="id in models" :key="id" :value="id">{{ id }}</option>
            </select>
          </label>
        </div>
        <p v-if="modelWarning" role="status" class="text-sm text-gray-500">
          {{ t('studio.chatModelError') }}
          <button type="button" class="underline" @click="modelRefresh++">{{ t('studio.tryAgain') }}</button>
        </p>
        <div :class="mobile ? 'mobile-capsule' : 'space-y-3'">
          <div v-if="attachments.length" class="chat-thumbs flex flex-wrap gap-2">
            <div v-for="(blob, i) in attachments" :key="i" class="relative">
              <ChatPhoto :blob="blob" :alt="t('studio.attachedImage', { n: i + 1 })" />
              <button type="button" class="absolute -right-1 -top-1 grid h-6 w-6 place-items-center rounded-full bg-gray-900 text-white"
                :aria-label="t('studio.removeImage', { n: i + 1 })" :disabled="busy || attaching" @click="removeImage(i)">
                <Icon name="x" size="sm" />
              </button>
            </div>
          </div>
          <div :class="mobile ? 'mobile-row' : 'flex items-start gap-2'">
            <button type="button" class="grid h-11 w-11 shrink-0 place-items-center rounded-full border border-gray-200 text-primary-600 hover:bg-primary-50 disabled:cursor-not-allowed disabled:opacity-40 dark:border-dark-600 dark:text-primary-300 dark:hover:bg-dark-700"
              :disabled="busy || attaching || !supported || attachments.length >= chatImageLimit"
              :aria-label="t('studio.attachImages')" :title="t('studio.attachImages')" @click="fileInput?.click()">
              <Icon name="plus" size="md" />
            </button>
            <input ref="fileInput" type="file" accept="image/*" multiple hidden @change="pickImages" />
            <textarea
              ref="input"
              v-model="draft"
              :required="!attachments.length"
              :disabled="preparing"
              maxlength="32000"
              :rows="mobile ? 1 : 3"
              class="chat-input"
              :aria-label="t('studio.ask')"
              :placeholder="t(mobile ? 'studio.chatPlaceholder' : 'studio.ask')"
              @keydown.enter.exact="!$event.isComposing && ($event.preventDefault(), send())"
              @keydown.ctrl.enter.prevent="send"
              @keydown.meta.enter.prevent="send"
            />
            <template v-if="mobile">
              <button v-if="busy" type="button" class="mobile-send" :aria-label="t('studio.stopText')" @click="controller?.abort()">
                <span><i class="h-3 w-3 rounded-sm bg-white" /></span>
              </button>
              <button v-else type="submit" class="mobile-send" :aria-label="t('studio.sendText')" :disabled="!canSend">
                <span><Icon name="arrowUp" :stroke-width="2.2" /></span>
              </button>
            </template>
          </div>
        </div>
        <p v-if="group && (!mobile || !supported || attaching || hasOlderImages)" class="text-xs text-gray-500 dark:text-gray-400" role="status">
          {{ t(!supported ? 'studio.unsupportedImages' : attaching ? 'studio.processingImages' : 'studio.chatImageHint') }}
        </p>
        <p v-if="storageWarning" class="text-xs text-amber-600 dark:text-amber-400">{{ t('studio.chatLocalWarning') }}</p>
        <p v-if="error" role="alert" class="text-sm text-red-600">{{ error }}</p>
        <div v-if="!mobile" class="flex items-center justify-between gap-3">
          <span class="min-w-0 text-xs text-gray-500">{{ t('studio.enterHint') }} · {{ t('studio.groupBilling') }}</span>
          <button v-if="busy" type="button" class="chat-send is-stop" @click="controller?.abort()">
            {{ t('studio.stopText') }}
          </button>
          <button v-else class="chat-send" :disabled="!canSend">
            {{ t('studio.sendText') }}
          </button>
        </div>
      </form>
    </section>
    <template v-if="mobile">
      <ChatMobilePanel :open="panel === 'drawer'" kind="drawer" :label="t('studio.history')" @close="panel = null">
        <ChatMobileHistory :new-disabled="newDisabled" :items="history" :active="active" :busy="busy" @select="id => { selectThread(id); panel = null }"
          @new="startMobileChat" @remove="id => { panel = null; deleting = id }" />
      </ChatMobilePanel>
      <ChatMobilePanel :open="panel === 'photo'" kind="photo" :label="t('studio.batchPreview')" @close="panel = null">
        <ChatPhoto v-if="preview" :blob="preview" :alt="t('studio.batchPreview')" class="!h-full !w-full !rounded-none !border-0 !object-contain" />
      </ChatMobilePanel>
    </template>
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
import ChatAnswer from './ChatAnswer.vue'
import StudioGroupPicker from './StudioGroupPicker.vue'
import ChatPhoto from './ChatPhoto.vue'
import ChatMobileHistory from './ChatMobileHistory.vue'
import ChatMobilePanel from './ChatMobilePanel.vue'
import { useEventListener, useMediaQuery, useResizeObserver } from '@vueuse/core'
import { acceptsImages, chatImageLimit, compressChatImage, imageSlots, type ChatPhotos } from './chatImages'
import { initialModel, studioModelMatches, type StudioGroup } from './studioGroup'
import type { ApiKey } from '@/types'
import { listModels } from './gateway'
import { readItems, removeItems, saveChatPhotos, saveItem } from './storage'
import { chatImageHistory, chatMessages, textReply, type Exchange } from './textReply'
const { owner } = defineProps<{ owner: number }>(),
  { t } = useI18n()
const records = ref<Exchange[]>([])
const created = new Map<string, number>(),
  active = ref<string>(crypto.randomUUID()),
  draft = ref(''),
  deleting = ref(''),
  error = ref(''),
  ready = ref(false)
const selected = ref<ApiKey>(),
  model = ref(''),
  models = ref<string[]>([]),
  modelWarning = ref(false),
  modelRefresh = ref(0),
  fetchingModels = ref(false)
const groupPicker = ref<InstanceType<typeof StudioGroupPicker>>()
const catalog = ref<StudioGroup>()
const group = computed(() => selected.value?.group || catalog.value)
const supported = computed(() => acceptsImages(group.value?.platform))
const fileInput = ref<HTMLInputElement>()
const attachments = ref<Blob[]>([])
const photos = ref(new Map<string, Blob[]>())
const attaching = ref(false)
const preparing = ref(false)
const storageWarning = ref(false)
const canSend = computed(() => ready.value && !busy.value && !attaching.value && !!group.value && !!model.value.trim()
  && (attachments.value.length ? supported.value : !!draft.value.trim()))
function removeImage(index: number) {
  attachments.value.splice(index, 1)
  if (error.value === t('studio.imageLimit')) error.value = ''
}
function pickImages(event: Event) {
  const input = event.target as HTMLInputElement
  if (input.files) void attach(input.files)
  input.value = ''
}
function paste(event: ClipboardEvent) {
  if (!event.clipboardData?.files.length) return
  event.preventDefault()
  void attach(event.clipboardData.files)
}
async function attach(files?: FileList) {
  if (!files?.length || busy.value || attaching.value) return
  if (!supported.value) { error.value = t('studio.unsupportedImages'); return }
  const count = imageSlots(attachments.value.length, files.length)
  error.value = count < files.length ? t('studio.imageLimit') : ''
  const target = attachments.value
  attaching.value = true
  try {
    for (const file of Array.from(files).slice(0, count)) {
      try {
        const jpeg = await compressChatImage(file)
        if (lifetime.signal.aborted || target !== attachments.value) break
        target.push(jpeg)
      } catch {
        if (target === attachments.value) error.value = t('studio.invalidChatImage')
      }
    }
  } finally {
    attaching.value = false
  }
}
const visible = computed(() => records.value.filter((r) => r.thread === active.value))
const hasOlderImages = computed(() => chatImageHistory(visible.value).hasOlder)
const history = computed(() => {
  const threads = new Map<string, { id: string; title: string; at: number }>()
  for (const row of records.value) {
    const title = threads.get(row.thread)?.title || row.prompt || t('studio.imageMessage')
    threads.set(row.thread, { id: row.thread, title, at: created.get(row.id) ?? Date.now() })
  }
  return [...threads.values()].reverse()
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
    if (el && follow) el.scrollTop = mobile.value && !visible.value.length ? 0 : el.scrollHeight
  })
}
const desktop = useMediaQuery('(min-width: 1024px)')
const mobile = computed(() => !desktop.value)
const panel = ref<'drawer' | 'sheet' | 'photo' | null>(null)
const preview = ref<Blob>()
watch(panel, value => { if (value !== 'photo') preview.value = undefined })
const input = ref<HTMLTextAreaElement>()
const viewport = ref<Record<string, string>>({})
const copied = ref('')
let copyTimer: ReturnType<typeof setTimeout>
async function copyAnswer(item: Exchange) {
  try {
    await navigator.clipboard.writeText(item.answer)
    copied.value = item.id
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => { copied.value = '' }, 1800)
  } catch {
    error.value = t('common.copyFailed')
  }
}
onBeforeUnmount(() => clearTimeout(copyTimer))
function suggest(text: string) {
  if (!draft.value.trim()) draft.value = text
  input.value?.focus({ preventScroll: true })
}
function resizeInput() {
  const el = input.value
  if (!el) return
  el.style.height = ''
  if (mobile.value) el.style.height = `${el.scrollHeight}px`
}
function measureViewport() {
  if (!mobile.value) return
  const vv = window.visualViewport
  if (vv && vv.scale === 1) {
    viewport.value = { '--chat-height': `${vv.height}px`, '--chat-top': `${vv.offsetTop}px` }
  }
  resizeInput()
}
watch(mobile, () => {
  panel.value = null
  resizeInput()
  measureViewport()
}, { flush: 'post' })
watch(draft, resizeInput, { flush: 'post' })
useEventListener(window.visualViewport, 'resize', measureViewport)
useEventListener(window.visualViewport, 'scroll', measureViewport)
useResizeObserver(transcript, () => { if (mobile.value) scrollEnd() })
onMounted(measureViewport)
function selectThread(id: string) {
  active.value = id
  attachments.value = []
  draft.value = ''
  error.value = ''
  follow = true
  scrollEnd()
}
const newDisabled = computed(() => busy.value || !visible.value.length)
function startMobileChat() {
  if (newDisabled.value) return
  panel.value = null
  startNew()
  input.value?.focus({ preventScroll: true })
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
    for (const row of records.value) if (row.thread === id) photos.value.delete(row.id)
    records.value = records.value.filter((r) => r.thread !== id)
    if (active.value === id) startNew()
  } catch {
    error.value = t('studio.storageFail')
  } finally {
    deleting.value = ''
  }
}
watch([selected, modelRefresh, catalog], async ([k, , preview], _, cleanup) => {
  if (error.value === t('studio.unsupportedImages')) error.value = ''
  const req = new AbortController()
  cleanup(() => req.abort())
  model.value = ''
  models.value = []
  modelWarning.value = false
  fetchingModels.value = !!k
  if (preview) {
    models.value = preview.catalogModels
    model.value = initialModel(preview, 'chat')
    return
  }
  if (!k) return
  try {
    const ids = await listModels(k.key, req.signal)
    if (req.signal.aborted) return
    models.value = ids.filter((id) => studioModelMatches(id, 'chat'))
    model.value = models.value[0] || ''
  } catch {
    if (!req.signal.aborted) modelWarning.value = true
  } finally {
    if (!req.signal.aborted) fetchingModels.value = false
  }
})
onMounted(async () => {
  try {
    records.value = await readItems<Exchange>(owner, collection, created)
    const images = await readItems<ChatPhotos>(owner, 'chat-images')
    photos.value = new Map(images.map(item => [item.id, item.photos]))
  } catch {
    storageWarning.value = true
  } finally {
    ready.value = true
  }
})
onBeforeUnmount(() => {
  lifetime.abort()
  controller?.abort()
})
async function send() {
  if (!canSend.value) return
  const prompt = draft.value.trim()
  const name = model.value.trim()
  const images = [...attachments.value]
  const request = new AbortController()
  controller = request
  const row: Exchange = {
    id: crypto.randomUUID(), thread: active.value, prompt, answer: '', model: name,
    complete: false, imageCount: images.length
  }
  preparing.value = true
  inFlight.value = row.id
  error.value = ''
  try {
    const key = selected.value ?? await groupPicker.value?.acquire()
    if (!key || request.signal.aborted) return
    const messages = await chatMessages(visible.value, prompt, images, photos.value, supported.value)
    if (request.signal.aborted) return
    created.set(row.id, Date.now())
    records.value.push(row)
    const stored = records.value[records.value.length - 1]
    if (images.length) photos.value.set(row.id, images)
    draft.value = ''
    attachments.value = []
    preparing.value = false
    follow = true
    scrollEnd()
    async function persist() {
      try {
        await saveItem(owner, collection, stored)
        return true
      } catch {
        storageWarning.value = true
        return false
      }
    }
    const saved = await persist()
    if (saved && images.length) {
      try {
        const changed = await saveChatPhotos(owner, { id: row.id, photos: images })
        for (const item of changed) photos.value.set(item.id, item.photos)
      } catch {
        storageWarning.value = true
      }
    }
    let lastWrite = 0
    try {
      const ended = await textReply(key.key, name, messages, request.signal, async text => {
        stored.answer += text
        if (Date.now() - lastWrite >= 200) {
          await persist()
          lastWrite = Date.now()
          scrollEnd()
        }
      })
      stored.complete = ended && !!stored.answer
      if (!stored.answer) error.value = t('studio.noAnswer')
    } finally {
      await persist()
    }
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
    preparing.value = false
    inFlight.value = ''
    controller = undefined
    scrollEnd()
  }
}
</script>

<style scoped src="./chatMobile.css"></style>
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
    width: 16rem;
  }
  .chat-field-wide {
    width: 19rem;
  }
}
.chat-field :deep(.input) {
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
