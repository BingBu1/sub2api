<template>
  <section class="space-y-4">
    <header>
      <h1 class="text-2xl font-semibold">{{ t(`studio.${mode}`) }}</h1>
      <p class="mt-1 text-sm text-gray-500">{{ t('studio.local') }}</p>
    </header>
    <div class="flex flex-wrap items-end gap-3">
      <label class="min-w-40 flex-1 text-sm"
        >{{ t('studio.key')
        }}<select v-model="keyId" class="input mt-1 w-full" :disabled="busy">
          <option v-for="k in keys" :key="k.id" :value="k.id">{{ k.name }}</option>
        </select></label
      >
      <label class="min-w-48 flex-1 text-sm"
        >{{ t('studio.model')
        }}<input
          v-model="model"
          class="input mt-1 w-full"
          list="studio-models"
          :disabled="busy"
          :placeholder="t('studio.modelHint')" /><datalist id="studio-models">
          <option v-for="m in models" :key="m" :value="m" /></datalist
      ></label>
      <label class="min-w-32 flex-1 text-sm"
        >{{ t('studio.thread')
        }}<select v-model="thread" :disabled="busy" class="input mt-1 w-full">
          <option v-for="id in threads" :key="id" :value="id">
            {{ turns.find((turn) => turn.thread === id)?.prompt.slice(0, 32) || t('studio.newChatName') }}
          </option>
        </select></label
      >
      <button class="btn btn-secondary" :disabled="busy" @click="newThread">
        ＋ {{ t('studio.newChat') }}
      </button>
    </div>
    <p v-if="!loading && !keys.length" class="text-sm">
      {{ t('studio.noKey') }}
      <RouterLink class="text-primary-600 underline" to="/keys">{{ t('studio.manageKeys') }}</RouterLink>
    </p>
    <p v-if="modelWarning" role="status" class="text-sm text-gray-500">{{ t('studio.modelListError') }}</p>
    <p v-if="error" role="alert" class="text-red-600">{{ error }}</p>
    <p v-if="!visible.length" class="card p-8 text-center text-gray-500">
      {{ t(loading ? 'studio.loading' : mode === 'image' ? 'studio.emptyImage' : 'studio.emptyVideo') }}
    </p>
    <article v-for="turn in visible" :key="turn.id" class="card space-y-3 p-4">
      <p class="whitespace-pre-wrap break-words font-medium">{{ turn.prompt }}</p>
      <p class="text-xs text-gray-500">{{ turn.model }} · {{ t(`studio.${turn.status}`) }}</p>
      <p v-if="turn.error" class="break-words text-sm text-red-600">{{ turn.error }}</p>
      <img
        v-if="turn.image"
        :src="turn.image"
        :alt="t('studio.imageResult')"
        class="max-h-96 max-w-full rounded-lg object-contain"
        referrerpolicy="no-referrer"
      />
      <button
        v-if="turn.status === 'pending'"
        class="btn btn-secondary btn-sm"
        :disabled="checking.has(turn.id)"
        @click="poll(turn)"
      >
        {{ t('studio.poll') }}
      </button>
      <template v-if="turn.task && turn.status === 'ready'">
        <button
          v-if="!videos[turn.id]"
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
    <form class="card space-y-3 p-4" @submit.prevent="send">
      <label class="block text-sm font-medium"
        >{{ t('studio.prompt')
        }}<textarea
          v-model="prompt"
          required
          maxlength="12000"
          rows="3"
          class="input mt-2 w-full"
          :disabled="busy || loading"
        />
      </label>
      <div v-if="mode === 'image'" class="flex flex-wrap items-center gap-3 text-sm">
        <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="picker?.click()">
          {{ t('studio.reference') }}</button
        ><input
          ref="picker"
          type="file"
          hidden
          accept="image/png,image/jpeg,image/webp,image/gif"
          @change="attach"
        />
        <template v-if="reference"
          ><img :src="reference" class="h-12 w-12 rounded object-cover" alt="" /><button
            type="button"
            :aria-label="t('studio.clearRef')"
            @click="reference = ''"
          >
            ×
          </button></template
        >
        <label v-else-if="lastImage"
          ><input v-model="withContext" type="checkbox" /> {{ t('studio.usePrevious') }}</label
        >
      </div>
      <label v-else-if="visible.length" class="block text-sm"
        ><input v-model="withContext" type="checkbox" /> {{ t('studio.continueVideo') }}</label
      >
      <div class="flex flex-wrap items-center justify-between gap-3">
        <span class="text-sm text-gray-500"
          >{{ t('studio.billing') }}
          {{ mode === 'video' && /seedance/i.test(model) ? t('studio.seedanceHint') : '' }}</span
        ><button
          class="btn btn-primary"
          :disabled="!loaded || busy || !key || !prompt.trim() || !model.trim()"
        >
          {{ t(busy ? 'studio.sending' : 'studio.send') }}
        </button>
      </div>
    </form>
  </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { list } from '@/api/keys'
import type { ApiKey } from '@/types'
import { readItems, saveItem, type Mode, type Turn } from './storage'
import { checkVideo, generateImage, listModels, loadVideo, submitVideo, uploadedImage } from './gateway'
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
const threads = computed(() => Array.from(new Set([thread.value, ...turns.value.map((turn) => turn.thread)])))
const lastImage = computed(() => [...visible.value].reverse().find((turn) => turn.image)?.image)
const withContext = ref(true),
  reference = ref(''),
  picker = ref<HTMLInputElement>()
const loading = ref(true),
  loaded = ref(false),
  busy = ref(false),
  modelWarning = ref(false),
  error = ref('')
const videos = ref<Record<string, { url: string; extension?: string }>>({}),
  checking = ref(new Set<string>())
const lifetime = new AbortController()
let timer: ReturnType<typeof setInterval> | undefined
const message = (e: unknown) => (e instanceof Error ? e.message : t('studio.error'))
function newThread() {
  thread.value = crypto.randomUUID()
}
watch(thread, () => {
  prompt.value = ''
  reference.value = ''
  withContext.value = true
})
watch(key, async (selected, _, cleanup) => {
  const request = new AbortController()
  cleanup(() => request.abort())
  models.value = []
  model.value = ''
  modelWarning.value = false
  if (!selected) return
  try {
    const ids = await listModels(selected.key, request.signal)
    if (request.signal.aborted) return
    const pattern =
      props.mode === 'video' ? /video|seedance|hailuo|veo/i : /image|imagine|banana|imagen|绘图|生图/i
    models.value = ids.filter((id) => pattern.test(id) && (props.mode !== 'image' || !/video/i.test(id)))
    if (!model.value && models.value.length) model.value = models.value[0]
  } catch {
    if (!request.signal.aborted) modelWarning.value = true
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
      if (turn.status === 'sending') {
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
    if (props.mode === 'video' && !lifetime.signal.aborted) {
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
async function attach(e: Event) {
  const input = e.target as HTMLInputElement,
    file = input.files?.[0]
  input.value = ''
  if (!file) return
  try {
    reference.value = await uploadedImage(file)
  } catch {
    error.value = t('studio.imageFile')
  }
}
async function send() {
  const selected = key.value,
    text = prompt.value.trim(),
    modelId = model.value.trim()
  if (!selected || !text || !modelId || busy.value || !loaded.value) return
  busy.value = true
  error.value = ''
  const prev = reference.value || (withContext.value ? lastImage.value : undefined)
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
    status: 'sending'
  })
  const turn = turns.value[turns.value.length - 1]
  if (!(await save(turn))) {
    turns.value.pop()
    busy.value = false
    return
  }
  try {
    if (props.mode === 'image') {
      turn.image = await generateImage(selected.key, modelId, text, prev, lifetime.signal)
      turn.status = 'ready'
    } else {
      turn.task = await submitVideo(
        selected.key,
        modelId,
        context ? `${context}\n${text}` : text,
        lifetime.signal
      )
      turn.status = 'pending'
    }
    prompt.value = ''
    reference.value = ''
  } catch (e) {
    if (!lifetime.signal.aborted) {
      turn.status = 'failed'
      turn.error = message(e)
    }
  } finally {
    if (!lifetime.signal.aborted) await save(turn)
    busy.value = false
  }
}
function pollVisible() {
  if (document.hidden) return
  for (const turn of visible.value) if (turn.status === 'pending' && !turn.error) void poll(turn)
}
async function poll(turn: Turn) {
  if (checking.value.has(turn.id)) return
  const selected = keys.value.find((k) => k.id === turn.keyId)
  if (!selected) {
    turn.error = t('studio.keyMissing')
    return
  }
  checking.value.add(turn.id)
  try {
    const update = await checkVideo(selected.key, turn, lifetime.signal)
    Object.assign(turn, { error: undefined }, update)
    if (update.status !== 'pending') await save(turn)
  } catch (e) {
    if (!lifetime.signal.aborted) turn.error = message(e)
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
