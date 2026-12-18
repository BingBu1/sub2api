<template>
  <section class="studio-workspace">
    <!-- 左侧：生成设置（UU API 风格） -->
    <aside class="studio-settings" :aria-label="t('studio.group')">
      <header class="studio-settings-head">
        <h1 class="text-base font-semibold">{{ t(`studio.${mode}`) }}</h1>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="newThread">
          ＋ {{ t('studio.newChat') }}
        </button>
      </header>

      <!-- 对话记录 -->
      <div class="studio-thread">
        <h2 class="text-xs font-semibold text-gray-500">{{ t('studio.history') }}</h2>
        <select
          v-if="mode === 'video'"
          v-model="thread"
          class="input mt-1 w-full"
          :aria-label="t('studio.thread')"
          :disabled="busy"
        >
          <option v-for="id in threads" :key="id" :value="id">{{ threadTitle(id) }}</option>
        </select>
        <ul v-else class="mt-1 max-h-24 space-y-1 overflow-y-auto">
          <li v-for="id in threads" :key="id" class="min-w-0">
            <button
              type="button"
              class="w-full truncate rounded-lg px-2 py-1.5 text-left text-sm"
              :class="id === thread ? 'bg-primary-50 font-semibold dark:bg-primary-900/30' : 'hover:bg-gray-100 dark:hover:bg-dark-800'"
              :aria-current="id === thread ? 'true' : undefined"
              :disabled="busy"
              @click="thread = id"
            >
              {{ threadTitle(id) }}
            </button>
          </li>
        </ul>
      </div>

      <form
        class="studio-form"
        @submit.prevent="send"
        @dragover.prevent="supportsReferences && !busy"
        @drop.prevent="attachFiles($event.dataTransfer?.files)"
        @paste="pasteFiles"
      >
        <!-- 计费密钥 -->
        <label class="studio-field">
          <span>{{ t(mode === 'video' ? 'studio.videoKey' : 'studio.key') }}</span>
          <select v-model="keyId" class="input w-full" :disabled="busy || loading">
            <option v-for="k in keys" :key="k.id" :value="k.id">
              {{ mode === 'video' && k.group?.name && k.group.name !== k.name ? `${k.group.name} · ${k.name}` : k.name }}
            </option>
          </select>
        </label>

        <!-- 模型 -->
        <label class="studio-field">
          <span>{{ t('studio.model') }}</span>
          <select v-if="!manualModel" v-model="model" class="input w-full" :disabled="busy || fetchingModels">
            <option v-if="!models.length" value="">{{ t(fetchingModels ? 'studio.loading' : 'studio.modelHint') }}</option>
            <option v-for="id in models" :key="id" :value="id">{{ id }}</option>
          </select>
          <input v-else v-model="model" class="input w-full" :disabled="busy" :placeholder="t('studio.modelHint')" />
        </label>

        <div v-if="!loading && !keys.length" class="text-xs text-gray-500">
          {{ t('studio.noKey') }} <RouterLink class="text-primary-600 underline" to="/keys">{{ t('studio.manageKeys') }}</RouterLink>
        </div>
        <p v-else-if="modelWarning" role="status" class="text-xs text-gray-500">{{ t('studio.modelListError') }}</p>
        <div v-if="key" class="flex flex-wrap gap-3 text-xs text-primary-600 dark:text-primary-400">
          <button v-if="models.length" type="button" class="underline" :disabled="busy" @click="toggleModel">
            {{ t(manualModel ? 'studio.modelList' : 'studio.manualModel') }}
          </button>
          <button type="button" class="underline" :disabled="busy || fetchingModels" @click="modelRefresh++">
            {{ t('studio.refreshModels') }}
          </button>
        </div>

        <!-- 视频参数 -->
        <template v-if="mode === 'video' && videoControls">
          <div class="studio-grid-3">
            <label class="studio-field">{{ t('studio.resolution') }}
              <select v-model="resolution" class="input mt-1 w-full" :disabled="busy">
                <option v-for="value in resolutions" :key="value">{{ value }}</option>
              </select>
            </label>
            <label class="studio-field">{{ t('studio.duration') }}
              <select v-model.number="duration" class="input mt-1 w-full" :disabled="busy">
                <option v-for="value in durations" :key="value" :value="value">{{ t('studio.seconds', { value }) }}</option>
              </select>
            </label>
            <label class="studio-field">{{ t('studio.aspectRatio') }}
              <select v-model="ratio" class="input mt-1 w-full" :disabled="busy">
                <option v-for="value in ratios" :key="value">{{ value }}</option>
              </select>
            </label>
          </div>

          <div class="flex flex-wrap gap-2">
            <button
              v-for="kind in videoModes"
              :key="kind"
              type="button"
              class="btn btn-sm"
              :class="videoMode === kind ? 'btn-primary' : 'btn-secondary'"
              :aria-pressed="videoMode === kind"
              :disabled="busy"
              @click="videoMode = kind"
            >
              {{ t(`studio.${kind}`) }}
            </button>
          </div>

          <div v-if="seedance && videoMode === 'videoReference'" class="grid gap-2">
            <label class="studio-field">{{ t('studio.referenceVideoURL') }}
              <input v-model.trim="videoURL" class="input mt-1 w-full" type="url" placeholder="https://…" required :disabled="busy" />
            </label>
            <label v-if="discount" class="studio-field">{{ t('studio.referenceSeconds') }}
              <input v-model.number="referenceSeconds" class="input mt-1 w-full" type="number" min="0.01" max="3600" step="any" required :disabled="busy" />
            </label>
          </div>
        </template>

        <!-- 图片参数 -->
        <template v-if="mode === 'image' && geminiImage">
          <div class="studio-grid-2">
            <label class="studio-field">{{ t('studio.resolution') }}
              <select v-model="geminiSize" class="input mt-1 w-full" :disabled="busy">
                <option value="">{{ t('studio.automatic') }}</option>
                <option v-for="size in ['1K', '2K', '4K']" :key="size">{{ size }}</option>
              </select>
            </label>
            <label class="studio-field">{{ t('studio.aspectRatio') }}
              <select v-model="geminiRatio" class="input mt-1 w-full" :disabled="busy">
                <option value="">{{ t('studio.automatic') }}</option>
                <option v-for="value in ['1:1', '16:9', '9:16', '4:3', '3:4']" :key="value">{{ value }}</option>
              </select>
            </label>
          </div>
        </template>

        <template v-else-if="seedreamImage">
          <div class="studio-grid-3">
            <label class="studio-field">{{ t('studio.aspectRatio') }}
              <select v-model="seedreamRatio" class="input mt-1 w-full" :disabled="busy">
                <option v-for="value in ['1:1', '16:9', '9:16', '4:3', '3:4', '3:2', '2:3', '21:9']" :key="value">{{ value }}</option>
              </select>
            </label>
            <label class="studio-field">{{ t('studio.resolution') }}
              <select v-model="seedreamResolution" class="input mt-1 w-full" :disabled="busy">
                <option>1K</option><option>2K</option>
              </select>
            </label>
            <label class="studio-field">{{ t('studio.imageCount') }}
              <select v-model.number="seedreamCount" class="input mt-1 w-full" :disabled="busy">
                <option v-for="n in 4" :key="n" :value="n">{{ n }}</option>
              </select>
            </label>
          </div>
        </template>

        <template v-else-if="mode === 'image' && imageControls">
          <div class="studio-grid-2">
            <label class="studio-field">{{ t('studio.imageSize') }}
              <select v-model="imageSize" class="input mt-1 w-full" :disabled="busy">
                <option value="">{{ t('studio.automatic') }}</option>
                <option value="1024x1024">1:1 (1024×1024)</option>
                <option value="1536x1024">3:2 (1536×1024)</option>
                <option value="1024x1536">2:3 (1024×1536)</option>
              </select>
            </label>
            <label v-if="gptImage" class="studio-field">{{ t('studio.quality') }}
              <select v-model="imageQuality" class="input mt-1 w-full" :disabled="busy">
                <option value="">{{ t('studio.automatic') }}</option>
                <option value="low">{{ t('studio.low') }}</option>
                <option value="medium">{{ t('studio.medium') }}</option>
                <option value="high">{{ t('studio.high') }}</option>
              </select>
            </label>
            <label class="studio-field">{{ t('studio.imageCount') }}
              <select v-model.number="imageCount" class="input mt-1 w-full" :disabled="busy">
                <option v-for="n in 3" :key="n" :value="n">{{ n }}</option>
              </select>
            </label>
          </div>
        </template>

        <!-- 参考图 -->
        <div v-if="supportsReferences" class="studio-refs">
          <div class="flex flex-wrap items-center gap-2 text-xs">
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="busy || attaching || (showReferences && references.length >= referenceLimit)"
              @click="picker?.click()"
            >
              ＋ {{ t(mode === 'image' ? 'studio.addImages' : 'studio.addFirstFrame') }}
            </button>
            <input ref="picker" type="file" hidden :multiple="mode === 'image'" :accept="referenceFileTypes" @change="selectFiles" />
            <span class="text-gray-500">
              <template v-if="showReferences">{{ references.length }}/{{ referenceLimit }} · </template>{{ t('studio.imageDropHint') }}
            </span>
          </div>
          <div v-if="showReferences && references.length" class="mt-2 flex flex-wrap gap-2">
            <div v-for="(image, index) in references" :key="index" class="relative">
              <img :src="image" :alt="t('studio.referenceImage')" class="h-10 w-10 rounded object-cover" />
              <button v-if="seedreamImage" type="button" class="block text-xs text-primary-600" :disabled="busy" @click="mentionReference(index)">@{{ t('studio.referenceImage') }}{{ index + 1 }}</button>
              <button
                type="button"
                class="absolute -right-1 -top-1 rounded-full bg-gray-900 px-1 text-white"
                :aria-label="t('studio.clearRef')"
                :disabled="busy || attaching"
                @click="references.splice(index, 1)"
              >×</button>
            </div>
          </div>
        </div>

        <label v-if="mode === 'image' && reusableImage && !references.length" class="flex items-center gap-1 text-xs">
          <input v-model="withContext" type="checkbox" :disabled="busy" /> {{ t('studio.usePrevious') }}
        </label>

        <label v-if="mode === 'video' && visible.length" class="flex items-center gap-1 text-xs">
          <input v-model="withContext" type="checkbox" :disabled="busy" /> {{ t('studio.continueVideo') }}
        </label>

        <!-- 提示词 -->
        <label class="studio-field">
          <span>{{ t('studio.prompt') }}</span>
          <textarea
            v-model="prompt"
            required
            maxlength="12000"
            rows="5"
            class="input mt-1 w-full"
            :aria-label="t('studio.prompt')"
            :placeholder="t(mode === 'image' ? 'studio.emptyImage' : 'studio.emptyVideo')"
            :disabled="busy || loading"
            @keydown="promptKeydown"
          />
        </label>

        <div v-if="seedreamImage && /[@＠]$/.test(prompt) && references.length" class="flex flex-wrap gap-2" :aria-label="t('studio.referenceImage')">
          <button v-for="(src, index) in references" :key="index" class="btn btn-secondary btn-sm" type="button" @click="mentionReference(index)">
            <img :src="src" alt="" class="h-6 w-6 rounded object-cover" />{{ t('studio.referenceImage') }}{{ index + 1 }}
          </button>
        </div>

        <p v-if="error || invalidSeedreamReference" role="alert" class="break-words text-sm text-red-600 dark:text-red-400">
          {{ error || t('studio.seedreamReferenceFormat') }}
        </p>

        <button type="submit" class="btn btn-primary w-full" :disabled="!canSend">
          {{ t(busy ? 'studio.sending' : mode === 'video' ? 'studio.generateVideo' : 'studio.send') }}
        </button>

        <p class="text-xs text-gray-500">
          {{ t('studio.billing') }}{{ mode === 'video' && discount ? ' ' + t('studio.estimatedVideo') : '' }}
        </p>
      </form>
    </aside>

    <!-- 右侧：结果预览 -->
    <div class="studio-main">
      <header class="studio-main-head">
        <h2 class="text-sm font-semibold">{{ t(mode === 'image' ? 'studio.imageResult' : 'studio.video') }}</h2>
        <button
          v-if="failedTurns.length"
          type="button"
          class="btn btn-secondary btn-sm"
          :disabled="busy || removingFailed || failedTurns.some((turn) => checking.has(turn.id))"
          @click="requestFailedRemoval(failedTurns)"
        >
          {{ t('studio.clearFailed') }}
        </button>
      </header>

      <div ref="transcript" class="studio-transcript" @scroll="trackScroll">
        <div v-if="!visible.length" class="mx-auto grid h-full min-h-48 w-full max-w-3xl content-center justify-items-start gap-3 py-6">
          <span class="flex h-11 w-11 items-center justify-center rounded-xl bg-primary-50 text-xl text-primary-600 dark:bg-primary-900/30" aria-hidden="true">{{ mode === 'image' ? '◇' : '▷' }}</span>
          <h2 class="text-2xl font-semibold sm:text-3xl">{{ t(mode === 'image' ? 'studio.imageWelcome' : 'studio.videoWelcome') }}</h2>
          <p class="max-w-xl text-sm leading-relaxed text-gray-500">{{ t(mode === 'image' ? 'studio.emptyImage' : 'studio.emptyVideo') }}</p>
          <div class="flex flex-wrap gap-2">
            <button v-for="idea in ideas" :key="idea" type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="prompt = t(`studio.${idea}Prompt`)">
              {{ t(`studio.${idea}`) }}
            </button>
          </div>
        </div>

        <div v-else class="mx-auto w-full max-w-4xl space-y-3 py-4">
          <article v-for="turn in visible" :key="turn.id" class="card space-y-3 p-4">
            <div class="flex flex-wrap items-start justify-between gap-2">
              <p class="min-w-0 whitespace-pre-wrap break-words font-medium">{{ turn.prompt }}</p>
              <button
                v-if="turn.status === 'failed'"
                type="button"
                class="btn btn-secondary btn-sm"
                :disabled="busy || removingFailed || checking.has(turn.id)"
                @click="requestFailedRemoval([turn])"
              >
                {{ t('studio.removeFailed') }}
              </button>
            </div>
            <p class="text-xs text-gray-500">{{ turn.model }} · {{ t(`studio.${turn.submissionState || turn.status}`) }}</p>
            <p v-if="turn.task?.startsWith('studio-')" class="break-all text-xs text-gray-500">{{ t('studio.submissionID') }} {{ turn.task }}</p>
            <p v-if="turn.released" class="text-sm text-red-600">{{ t('studio.released') }}</p>
            <p v-if="turn.error" class="break-words text-sm text-red-600">{{ turn.error }}</p>
            <div v-if="turn.references?.length" class="flex items-center gap-2 text-xs">
              <span>{{ t('studio.usedReferences') }}</span>
              <img v-for="(src, index) in turn.references" :key="index" :src="src" :alt="`${t('studio.referenceImage')} ${index + 1}`" class="h-9 w-9 rounded object-cover" referrerpolicy="no-referrer" />
              <button type="button" class="btn btn-secondary btn-sm" :disabled="busy || attaching" @click="references = [...turn.references]">{{ t('studio.reuseReferences') }}</button>
            </div>
            <div v-for="(image, index) in turn.images || (turn.image ? [turn.image] : [])" :key="index">
              <img :src="image" :alt="t('studio.imageResult')" class="max-h-96 max-w-full rounded-lg object-contain" referrerpolicy="no-referrer" />
              <a :href="image" :download="safeRemote(image) ? undefined : `image-${index + 1}`" target="_blank" rel="noopener noreferrer" class="text-xs underline">{{ t(safeRemote(image) ? 'studio.openOriginalImage' : 'studio.download') }}</a>
            </div>
            <button
              v-if="turn.status === 'pending'"
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="checking.has(turn.id)"
              @click="poll(turn)"
            >
              {{ t('studio.poll') }}
            </button>
            <template v-if="mode === 'video' && turn.task && turn.status === 'ready'">
              <button
                v-if="!videos[turn.id]"
                type="button"
                class="btn btn-secondary"
                :disabled="checking.has(turn.id)"
                @click="preview(turn)"
              >
                {{ t('studio.preview') }}
              </button>
              <template v-else
                ><video
                  controls
                  preload="metadata"
                  :src="videos[turn.id].url"
                  class="max-h-96 max-w-full rounded-lg"
                /><a
                  class="btn btn-secondary btn-sm"
                  :href="videos[turn.id].url"
                  :download="
                    videos[turn.id].extension ? `video-${turn.id}.${videos[turn.id].extension}` : undefined
                  "
                  target="_blank"
                  rel="noopener noreferrer"
                  >{{ t(videos[turn.id].extension ? 'studio.download' : 'studio.originalVideo') }}</a
                ></template
              >
            </template>
          </article>
        </div>
      </div>
    </div>

    <ConfirmDialog
      :show="!!failedRemoval"
      :title="t(failedRemoval?.length === 1 ? 'studio.removeFailed' : 'studio.clearFailed')"
      :message="t('studio.removeFailedHint')"
      :confirm-text="t('common.delete')"
      danger
      @cancel="failedRemoval = undefined"
      @confirm="removeFailed"
    />
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { list } from '@/api/keys'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import type { ApiKey } from '@/types'
import { readItems, removeItems, saveItem, safeRemote, type Mode, type Turn } from './storage'
import { checkImage, checkVideo, generateImage, isGrokVideo, isSeedance, isSeedreamImage, isSeedreamReference, listModels, loadVideo, submitSeedreamImage, submitVideo, uploadedImage, videoReference } from './gateway'
const props = defineProps<{ owner: number; mode: Mode }>()
const route = useRoute(),
  { t } = useI18n()
const keys = ref<ApiKey[]>([]),
  keyId = ref<number>(),
  key = computed(() => keys.value.find((k) => k.id === keyId.value))
const turns = ref<Turn[]>([]),
  thread = ref<string>(crypto.randomUUID()),
  prompt = ref(''),
  model = ref(''),
  models = ref<string[]>([])
const visible = computed(() => turns.value.filter((turn) => turn.thread === thread.value))
const failedTurns = computed(() => visible.value.filter((turn) => turn.status === 'failed'))
const failedRemoval = ref<string[]>()
const removingFailed = ref(false)
const threads = computed(() => Array.from(new Set([thread.value, ...turns.value.map((turn) => turn.thread).reverse()])))
function threadTitle(id: string) {
  return turns.value.find((turn) => turn.thread === id)?.prompt.slice(0, 32) || t('studio.newChatName')
}
const lastImage = computed(() => [...visible.value].reverse().flatMap((turn) => turn.images || (turn.image ? [turn.image] : []))[0])
const withContext = ref(true)
const references = ref<string[]>([])
const picker = ref<HTMLInputElement>()
const attaching = ref(false)
const transcript = ref<HTMLElement>()
let following = true
function trackScroll() {
  const el = transcript.value
  if (el) following = el.scrollHeight - el.clientHeight - el.scrollTop < 64
}
watch(visible, async () => {
  await nextTick()
  if (following && transcript.value) transcript.value.scrollTop = transcript.value.scrollHeight
}, { deep: true })
const loading = ref(true)
const loaded = ref(false)
const busy = ref(false)
const modelWarning = ref(false)
const fetchingModels = ref(false)
const manualModel = ref(false)
const modelRefresh = ref(0)
const error = ref('')
const ideas = computed(() => props.mode === 'image' ? ['productPhoto', 'illustration', 'landscape'] : ['productShot', 'cinematic'])
const imageSize = ref('')
const geminiImage = computed(() => /image|banana/i.test(model.value) && (key.value?.group?.platform === 'gemini' || /^gemini-/i.test(model.value)))
const seedreamResolution = ref<'1K' | '2K'>('2K')
const seedreamRatio = ref('1:1')
const seedreamCount = ref(1)
const geminiSize = ref('')
const geminiRatio = ref('')
const imageQuality = ref('')
const imageCount = ref(1)
const gptImage = computed(() => /gpt-image/i.test(model.value))
const imageControls = computed(() => gptImage.value || /grok-imagine/i.test(model.value))
const seedance = computed(() => isSeedance(model.value))
const discount = computed(() => seedance.value && /-discount$/i.test(model.value))
const grok = computed(() => isGrokVideo(model.value))
const videoControls = computed(() => seedance.value || grok.value)
const resolutions = computed(() => discount.value ? ['720p', '1080p'] : ['480p', '720p'])
const durations = computed(() => {
  const max = discount.value && /2\.5/.test(model.value) ? 30 : seedance.value ? 15 : 10
  const min = seedance.value ? 4 : 1
  return Array.from({ length: max - min + 1 }, (_, i) => min + i)
})
const ratios = computed(() => discount.value ? ['16:9', '9:16'] : ['16:9', '9:16', '1:1', '4:3', '3:4'])
const resolution = ref('720p'), duration = ref(5), ratio = ref('16:9')
const videoMode = ref<'textVideo' | 'firstFrame' | 'videoReference'>('textVideo')
const videoModes = computed(() => seedance.value
  ? (['textVideo', 'firstFrame', 'videoReference'] as const)
  : (['textVideo', 'firstFrame'] as const))
const videoURL = ref('')
const referenceSeconds = ref<number | string>('')
const seedreamImage = computed(() => props.mode === 'image' && isSeedreamImage(model.value))
const supportsReferences = computed(() =>
  props.mode === 'image' || (videoControls.value && videoMode.value !== 'videoReference')
)
const showReferences = computed(() => props.mode === 'image' || videoMode.value === 'firstFrame')
const referenceFileTypes = computed(() => seedreamImage.value
  ? 'image/png,image/jpeg,image/webp'
  : 'image/png,image/jpeg,image/webp,image/gif')
const invalidSeedreamReference = computed(() => seedreamImage.value && !references.value.every(isSeedreamReference))
const reusableImage = computed(() => seedreamImage.value && !isSeedreamReference(lastImage.value) ? undefined : lastImage.value)
const referenceLimit = computed(() => props.mode === 'image' ? 3 : 1)
const canSend = computed(() => {
  if (!loaded.value || loading.value || fetchingModels.value || busy.value || removingFailed.value || attaching.value || !key.value || !prompt.value.trim() || !model.value.trim()) return false
  if (invalidSeedreamReference.value) return false
  if (props.mode !== 'video' || !videoControls.value) return true
  if (videoMode.value === 'firstFrame') return references.value.length === 1
  if (videoMode.value !== 'videoReference') return true
  const seconds = Number(referenceSeconds.value)
  return safeRemote(videoURL.value) && (!discount.value || (seconds > 0 && seconds <= 3600))
})
watch(model, () => {
  videoMode.value = 'textVideo'
  if (!resolutions.value.includes(resolution.value)) resolution.value = '720p'
  if (!durations.value.includes(duration.value)) duration.value = 5
  if (!ratios.value.includes(ratio.value)) ratio.value = '16:9'
})
function toggleModel() {
  manualModel.value = !manualModel.value
  if (!manualModel.value && !models.value.includes(model.value)) model.value = models.value[0] || ''
}
function mentionReference(index: number) {
  prompt.value = prompt.value.replace(/[@＠]$/, '') + `@${t('studio.referenceImage')}${index + 1} `
}
function promptKeydown(event: KeyboardEvent) {
  if (event.key !== 'Enter' || event.shiftKey || event.isComposing || event.keyCode === 229) return
  event.preventDefault()
  void send()
}
const videos = ref<Record<string, { url: string; extension?: string }>>({}),
  checking = ref(new Set<string>())
const lifetime = new AbortController()
let timer: ReturnType<typeof setInterval> | undefined
const message = (e: unknown) => (e instanceof Error ? e.message : t('studio.error'))
function requestFailedRemoval(records: Turn[]) {
  failedRemoval.value = records.map((record) => record.id)
}
async function removeFailed() {
  if (!failedRemoval.value || removingFailed.value || busy.value) return
  const selected = new Set(failedRemoval.value)
  failedRemoval.value = undefined
  const ids = failedTurns.value
    .filter((turn) => selected.has(turn.id) && !checking.value.has(turn.id))
    .map((turn) => turn.id)
  if (!ids.length) return
  removingFailed.value = true
  error.value = ''
  try {
    await removeItems(props.owner, props.mode, ids)
    const removed = new Set(ids)
    turns.value = turns.value.filter((turn) => !removed.has(turn.id))
  } catch {
    error.value = t('studio.storageError')
  } finally {
    removingFailed.value = false
  }
}
function newThread() {
  thread.value = crypto.randomUUID()
}
watch(thread, () => {
  prompt.value = ''
  references.value = props.mode === 'image'
    ? [...(turns.value.filter(turn => turn.thread === thread.value).at(-1)?.references || [])]
    : []
  videoURL.value = ''
  referenceSeconds.value = ''
  withContext.value = true
  following = true
})
watch([key, modelRefresh], async ([selected], [previous], cleanup) => {
  const request = new AbortController()
  cleanup(() => request.abort())
  const current = previous?.id === selected?.id ? model.value : ''
  models.value = []
  model.value = current
  modelWarning.value = false
  fetchingModels.value = !!selected
  manualModel.value = false
  if (!selected) return
  try {
    const ids = await listModels(selected.key, request.signal, selected.group?.platform)
    if (request.signal.aborted) return
    const pattern =
      props.mode === 'video' ? /video|seedance|hailuo|veo/i : /image|imagine|banana|imagen|seedream|绘图|生图/i
    models.value = ids.filter((id) => pattern.test(id) && (props.mode !== 'image' || !/video/i.test(id)))
    manualModel.value = !models.value.length
    model.value = models.value.includes(current) ? current : models.value[0] || current
  } catch {
    if (!request.signal.aborted) {
      modelWarning.value = true
      manualModel.value = true
    }
  } finally {
    if (!request.signal.aborted) fetchingModels.value = false
  }
})
async function save(turn: Turn) {
  try {
    await saveItem(props.owner, props.mode, turn)
    return true
  } catch {
    error.value = t('studio.storageError')
    return false
  }
}
onMounted(async () => {
  try {
    turns.value = (await readItems<Turn>(props.owner, props.mode)) || []
    const requested = route.query.thread
    thread.value =
      turns.value.find((turn) => turn.thread === requested)?.thread ||
      turns.value[turns.value.length - 1]?.thread ||
      thread.value
    loaded.value = true
    for (const turn of turns.value) {
      if (turn.status === 'sending' && turn.task?.startsWith('studio-')) {
        turn.status = 'pending'
        turn.submissionState = 'unconfirmed'
      } else if (turn.status === 'sending') {
        turn.status = 'failed'
        turn.error = t('studio.interrupted')
      }
    }
    for (let page = 1; !lifetime.signal.aborted; page++) {
      const data = await list(page, 100, { status: 'active' }, { signal: lifetime.signal })
      keys.value.push(...data.items.filter((k) => k.status === 'active'))
      if (page >= data.pages || !data.items.length) break
    }
    keyId.value = keys.value[0]?.id
    if (!lifetime.signal.aborted) {
      pollVisible()
      timer = setInterval(pollVisible, 6000)
    }
  } catch (e) {
    if (!lifetime.signal.aborted) error.value = message(e)
  } finally {
    loading.value = false
  }
})
onBeforeUnmount(() => {
  lifetime.abort()
  clearInterval(timer)
  Object.values(videos.value).forEach((url) => URL.revokeObjectURL(url.url))
})
function selectFiles(event: Event) {
  const input = event.target as HTMLInputElement
  const files = Array.from(input.files || [])
  input.value = ''
  void attachFiles(files)
}
function pasteFiles(event: ClipboardEvent) {
  if (!supportsReferences.value || !event.clipboardData?.files.length) return
  event.preventDefault()
  void attachFiles(event.clipboardData.files)
}
async function attachFiles(files?: ArrayLike<File>) {
  if (!files?.length || !supportsReferences.value || busy.value || attaching.value) return
  const video = props.mode === 'video'
  const available = video ? 1 : referenceLimit.value - references.value.length
  if (available < 1) return
  const selected = Array.from(files).slice(0, available)
  const acceptedTypes = referenceFileTypes.value.split(',')
  if (selected.some((file) => !acceptedTypes.includes(file.type))) {
    error.value = t(seedreamImage.value ? 'studio.seedreamReferenceFormat' : 'studio.imageFile')
    return
  }
  const activeThread = thread.value
  const activeModel = model.value
  const kind = videoMode.value
  const stillActive = () => activeThread === thread.value && activeModel === model.value &&
    kind === videoMode.value && !lifetime.signal.aborted
  attaching.value = true
  error.value = ''
  try {
    const imported = await Promise.all(selected.map(video && seedance.value ? videoReference : uploadedImage))
    if (!stillActive()) return
    if (video) {
      references.value = imported
      videoMode.value = 'firstFrame'
    } else {
      references.value.push(...imported)
    }
  } catch {
    if (stillActive()) error.value = t(seedreamImage.value ? 'studio.seedreamReferenceFormat' : 'studio.imageFile')
  } finally {
    attaching.value = false
  }
}
async function send() {
  const selected = key.value, text = prompt.value.trim(), modelId = model.value.trim()
  if (!selected || !canSend.value) return
  busy.value = true
  following = true
  error.value = ''
  const previous = references.value.length
    ? [...references.value]
    : (withContext.value ? reusableImage.value : undefined)
  let requestPrompt = text
  if (seedreamImage.value) {
    const inputs = typeof previous === 'string' ? [previous] : previous || []
    const mentions = /[@＠](?:参考图|reference(?: image)?)([0-9]*)/gi
    if ([...text.matchAll(mentions)].some(match => !inputs.length || (match[1] && (+match[1] < 1 || +match[1] > inputs.length)))) {
      error.value = t('studio.missingReference'); busy.value = false; return
    }
    requestPrompt = text.replace(mentions, (_, number) => number ? `图${number}` : (inputs.length === 1 ? '图1' : '参考图片'))
  }
  const videoOptions = {
    duration: duration.value, resolution: resolution.value, ratio: ratio.value,
    firstFrame: videoMode.value === 'firstFrame' ? references.value[0] : undefined,
    referenceVideo: videoMode.value === 'videoReference' ? videoURL.value : undefined,
    referenceSeconds: Number(referenceSeconds.value)
  }
  const context =
    withContext.value && props.mode === 'video'
      ? visible.value
          .filter((turn) => turn.status !== 'failed')
          .map((turn) => turn.prompt)
          .join('\n')
          .slice(-8000)
      : ''
  const id = crypto.randomUUID()
  turns.value.push({
    id,
    thread: thread.value,
    keyId: selected.id,
    model: modelId,
    prompt: text,
    ...(seedreamImage.value && previous ? { references: typeof previous === 'string' ? [previous] : [...previous] } : {}),
    ...(props.mode === 'video' && isSeedance(modelId) ? { task: `studio-${id}` } : {}),
    status: 'sending'
  })
  const turn = turns.value[turns.value.length - 1]
  if (!(await save(turn))) {
    turns.value.pop()
    busy.value = false
    return
  }
  try {
    if (props.mode === 'image' && isSeedreamImage(modelId)) {
      turn.imageTask = await submitSeedreamImage(selected.key, modelId, requestPrompt, previous, lifetime.signal, {
        resolution: seedreamResolution.value, ratio: seedreamRatio.value, count: seedreamCount.value
      })
      turn.status = 'pending'
    } else if (props.mode === 'image') {
      turn.images = await generateImage(selected.key, modelId, text, previous, lifetime.signal, {
        platform: selected.group?.platform,
        // Media2 supports returning image bytes so saved Nano Banana turns survive URL expiry.
        inlineDelivery: geminiImage.value && selected.group_id === 20,
        ...(geminiImage.value && (geminiSize.value || geminiRatio.value) ? {
          imageConfig: { imageSize: geminiSize.value || undefined, aspectRatio: geminiRatio.value || undefined }
        } : {}),
        ...(imageControls.value ? { size: imageSize.value, quality: gptImage.value ? imageQuality.value : undefined, count: imageCount.value } : {})
      })
      turn.status = 'ready'
    } else {
      turn.task = await submitVideo(
        selected.key,
        modelId,
        context ? `${context}\n${text}` : text,
        lifetime.signal,
        videoControls.value ? videoOptions : undefined,
        id
      )
      if (turn.task?.startsWith('studio-')) turn.submissionState = 'submitting'
      turn.status = 'pending'
    }
    prompt.value = ''
    if (!isSeedreamImage(modelId)) references.value = []
    videoURL.value = ''
    referenceSeconds.value = ''
  } catch (e) {
    if (!lifetime.signal.aborted) {
      const status = (e as { status?: number })?.status
      if (turn.task?.startsWith('studio-') && (!status || status === 408 || status >= 500)) {
        turn.status = 'pending'
        turn.submissionState = 'unconfirmed'
        prompt.value = ''
      } else {
        turn.status = 'failed'
        turn.task = undefined
        turn.error = message(e)
      }
    }
  } finally {
    if (!lifetime.signal.aborted) await save(turn)
    busy.value = false
  }
}
function pollVisible() {
  if (document.hidden) return
  for (const turn of visible.value) if (turn.status === 'pending' && (turn.imageTask || (turn.task && !turn.error))) void poll(turn)
}
async function poll(turn: Turn) {
  if ((!turn.task && !turn.imageTask) || checking.value.has(turn.id)) return
  const selected = keys.value.find((k) => k.id === turn.keyId)
  if (!selected) {
    turn.error = t('studio.keyMissing')
    return
  }
  checking.value.add(turn.id)
  try {
    const update = turn.imageTask
      ? await checkImage(selected.key, turn.imageTask, lifetime.signal)
      : await checkVideo(selected.key, turn, lifetime.signal)
    const local = turn.task?.startsWith('studio-')
    const prior = turn.submissionState
    Object.assign(turn, { error: undefined }, update)
    if (update.status !== 'pending' || (local && prior !== turn.submissionState)) await save(turn)
  } catch (e) {
    if (!lifetime.signal.aborted) {
      const status = (e as { status?: number } | null)?.status
      if (turn.task?.startsWith('studio-') && (!status || status >= 500 || status === 404)) {
        turn.submissionState = 'unconfirmed'
        turn.error = status === 404 ? t('studio.localMissing') : undefined
        await save(turn)
      } else if (props.mode === 'image' && status === 404) {
        turn.status = 'failed'
        turn.error = t('studio.imageTaskMissing')
        await save(turn)
      } else {
        turn.error = message(e)
      }
    }
  } finally {
    checking.value.delete(turn.id)
  }
}
async function preview(turn: Turn) {
  if (checking.value.has(turn.id)) return
  checking.value.add(turn.id)
  try {
    const selected = keys.value.find((k) => k.id === turn.keyId)
    if (!selected && !turn.remoteVideo) throw new Error(t('studio.keyMissing'))
    try {
      videos.value[turn.id] = await loadVideo(selected?.key || '', turn, lifetime.signal)
    } catch (failure) {
      if (!turn.remoteVideo || lifetime.signal.aborted) throw failure
      videos.value[turn.id] = { url: turn.remoteVideo }
    }
  } catch (e) {
    if (!lifetime.signal.aborted) error.value = message(e)
  } finally {
    checking.value.delete(turn.id)
  }
}
</script>
<style scoped>
.studio-workspace {
  display: grid;
  min-width: 0;
  border: 1px solid rgb(148 163 184 / 25%);
  border-radius: 0.75rem;
  overflow: hidden;
}
.studio-settings {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  min-width: 0;
  padding: 0.75rem;
  border-bottom: 1px solid rgb(148 163 184 / 25%);
  background: rgb(148 163 184 / 6%);
}
.studio-settings-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}
.studio-form {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  min-width: 0;
}
.studio-field {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  min-width: 0;
  font-size: 0.75rem;
  line-height: 1rem;
}
.studio-grid-2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.5rem;
}
.studio-grid-3 {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0.5rem;
}
.studio-main {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}
.studio-main-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  padding: 0.5rem 1rem;
  border-bottom: 1px solid rgb(148 163 184 / 25%);
}
.studio-transcript {
  flex: 1;
  min-height: 13rem;
  padding: 0 1rem;
  overflow-y: auto;
}
@media (min-width: 1024px) {
  .studio-workspace {
    height: max(39rem, calc(100dvh - 10rem));
    grid-template-columns: 21rem minmax(0, 1fr);
    grid-template-rows: minmax(0, 1fr);
  }
  .studio-settings {
    min-height: 0;
    overflow-y: auto;
    border-bottom: 0;
    border-right: 1px solid rgb(148 163 184 / 25%);
  }
  .studio-transcript {
    min-height: 0;
  }
}
</style>
