<template>
  <section class="space-y-4">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-semibold">{{ t('studio.canvas') }}</h1>
        <p class="mt-1 text-sm text-gray-500">{{ t('studio.local') }}</p>
      </div>
      <button class="btn btn-primary" :disabled="!loaded" @click="createBoard">
        ＋ {{ t('studio.newBoard') }}
      </button>
    </header>
    <p v-if="error" role="alert" class="text-sm text-red-600">{{ error }}</p>
    <template v-if="board">
      <div class="flex flex-wrap items-center gap-2">
        <select
          v-model="active"
          @focus="save"
          class="input w-auto max-w-full"
          :aria-label="t('studio.boards')"
        >
          <option v-for="b in boards" :key="b.id" :value="b.id">{{ b.name || t('studio.untitled') }}</option>
        </select>
        <input
          v-model="board.name"
          @input="queueSave"
          maxlength="100"
          class="input w-44"
          :aria-label="t('studio.boardName')"
          @change="save"
        />
        <button class="btn btn-secondary" @click="addCard()">{{ t('studio.note') }}</button>
        <button class="btn btn-secondary" @click="picker?.click()">{{ t('studio.upload') }}</button>
        <input
          ref="picker"
          type="file"
          hidden
          accept="image/png,image/jpeg,image/webp,image/gif"
          @change="upload"
        />
        <button class="btn btn-secondary" :aria-expanded="showAssets" @click="toggleAssets">
          {{ t('studio.assets') }}
        </button>
      </div>
      <div v-if="showAssets" class="card flex flex-wrap gap-3 p-3">
        <span v-if="!assets.length">{{ t('studio.emptyAssets') }}</span>
        <button
          v-for="turn in assets"
          :key="turn.id"
          class="btn btn-secondary max-w-64"
          @click="addAsset(turn)"
        >
          <img v-if="turn.image" :src="turn.image" class="h-9 w-9 rounded object-cover" alt="" /><span
            class="truncate"
            >{{ turn.prompt }}</span
          >
        </button>
      </div>
      <div
        ref="surface"
        class="board-surface relative overflow-hidden rounded-xl border border-gray-200 dark:border-dark-700"
        @pointerdown="startDrag($event)"
        @pointermove="move"
        @pointerup="finish"
        @pointercancel="finish"
        @wheel.prevent="wheel"
      >
        <div
          class="absolute left-0 top-0 origin-top-left"
          :style="{ transform: `translate(${board.x}px, ${board.y}px) scale(${board.scale})` }"
        >
          <article
            v-for="card in board.cards"
            :key="card.id"
            class="card absolute w-52 overflow-hidden p-2 shadow-sm"
            :style="{ left: `${card.x}px`, top: `${card.y}px` }"
            @pointerdown.stop
          >
            <div class="mb-1 flex items-center justify-between">
              <button
                type="button"
                class="flex-1 cursor-move select-none text-left text-gray-500"
                :aria-label="t('studio.drag')"
                @pointerdown.stop="startDrag($event, card)"
              >
                ⠿</button
              ><button :aria-label="t('studio.clearCanvasCard')" @click="remove(card.id)">×</button>
            </div>
            <img
              v-if="card.image"
              :src="card.image"
              alt=""
              class="mb-1 max-h-52 w-full rounded object-contain"
              draggable="false"
            />
            <RouterLink
              v-if="card.videoThread"
              class="text-primary-600 underline"
              :to="{ path: '/studio/video', query: { thread: card.videoThread } }"
              >{{ t('studio.videoCard') }}</RouterLink
            >
            <textarea
              v-model="card.text"
              class="w-full resize-y rounded bg-transparent p-1 text-sm"
              :aria-label="t('studio.noteHint')"
              :placeholder="t('studio.noteHint')"
              @input="queueSave"
              @change="save"
            />
          </article>
        </div>
      </div>
      <footer class="flex flex-wrap items-center gap-2 text-sm">
        <button class="btn btn-secondary btn-sm" :aria-label="t('studio.zoomOut')" @click="zoom(1 / 1.2)">
          −</button
        ><span>{{ Math.round(board.scale * 100) }}%</span
        ><button class="btn btn-secondary btn-sm" :aria-label="t('studio.zoomIn')" @click="zoom(1.2)">
          ＋</button
        ><button class="btn btn-secondary btn-sm" @click="reset">{{ t('studio.reset') }}</button
        ><span class="text-gray-500">{{ t('studio.pan') }}</span
        ><span role="status" class="ml-auto text-gray-500">{{ saveStatus }}</span>
      </footer>
    </template>
  </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { readItems, saveItem, type Board, type Card, type Turn } from './storage'
import { uploadedImage } from './gateway'
const props = defineProps<{ owner: number }>()
const { t } = useI18n()
const boards = ref<Board[]>([]),
  active = ref(''),
  loaded = ref(false),
  error = ref(''),
  saveStatus = ref('')
const board = computed(() => boards.value.find((b) => b.id === active.value))
const surface = ref<HTMLElement>(),
  picker = ref<HTMLInputElement>(),
  showAssets = ref(false),
  assets = ref<Turn[]>([])
let saveTimer: ReturnType<typeof setTimeout> | undefined
async function save() {
  clearTimeout(saveTimer)
  if (!loaded.value || !board.value) return
  saveStatus.value = t('studio.saving')
  try {
    await saveItem(props.owner, 'boards', board.value)
    saveStatus.value = t('studio.saved')
  } catch {
    saveStatus.value = t('studio.storageError')
  }
}
function queueSave() {
  clearTimeout(saveTimer)
  saveTimer = setTimeout(save, 350)
}
function createBoard() {
  if (board.value) void save()
  const id = crypto.randomUUID()
  boards.value.push({
    id,
    name: `${t('studio.untitled')} ${boards.value.length + 1}`,
    x: 0,
    y: 0,
    scale: 1,
    cards: []
  })
  active.value = id
  void save()
}
onMounted(async () => {
  try {
    boards.value = (await readItems<Board>(props.owner, 'boards')) || []
    loaded.value = true
    if (!boards.value.length) createBoard()
    else active.value = boards.value[0].id
  } catch {
    error.value = t('studio.storageError')
  }
})
onBeforeUnmount(() => {
  if (saveTimer) {
    clearTimeout(saveTimer)
    void save()
  }
})
function addCard(text = '', image?: string, videoThread?: string) {
  const b = board.value
  if (!b) return
  const offset = (b.cards.length % 5) * 18
  b.cards.push({
    id: crypto.randomUUID(),
    text,
    image,
    videoThread,
    x: (28 - b.x) / b.scale + offset,
    y: (28 - b.y) / b.scale + offset
  })
  void save()
}
function remove(id: string) {
  if (board.value) {
    board.value.cards = board.value.cards.filter((c) => c.id !== id)
    void save()
  }
}
async function upload(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  try {
    addCard(file.name, await uploadedImage(file))
  } catch {
    error.value = t('studio.imageFile')
  }
}
async function toggleAssets() {
  showAssets.value = !showAssets.value
  if (!showAssets.value) return
  try {
    const records = await Promise.all(['image', 'video'].map((mode) => readItems<Turn>(props.owner, mode)))
    assets.value = records
      .flatMap((r) => r || [])
      .filter((r) => r.status === 'ready')
      .reverse()
  } catch {
    error.value = t('studio.storageError')
  }
}
function addAsset(turn: Turn) {
  addCard(turn.prompt, turn.image, turn.task ? turn.thread : undefined)
  showAssets.value = false
}
let drag: { pointer: number; card?: Card; x: number; y: number; left: number; top: number } | undefined
function startDrag(e: PointerEvent, card?: Card) {
  const b = board.value
  if (!b || e.button !== 0 || drag) return
  drag = { pointer: e.pointerId, card, x: e.clientX, y: e.clientY, left: card?.x ?? b.x, top: card?.y ?? b.y }
  surface.value?.setPointerCapture(e.pointerId)
}
function move(e: PointerEvent) {
  const b = board.value
  if (!b || drag?.pointer !== e.pointerId) return
  const target = drag.card || b,
    scale = drag.card ? b.scale : 1
  target.x = drag.left + (e.clientX - drag.x) / scale
  target.y = drag.top + (e.clientY - drag.y) / scale
}
function finish(e: PointerEvent) {
  if (drag?.pointer === e.pointerId) {
    drag = undefined
    void save()
  }
}
function zoom(
  factor: number,
  x = (surface.value?.clientWidth || 0) / 2,
  y = (surface.value?.clientHeight || 0) / 2
) {
  const b = board.value
  if (!b) return
  const scale = Math.max(0.2, Math.min(4, b.scale * factor))
  b.x = x - ((x - b.x) * scale) / b.scale
  b.y = y - ((y - b.y) * scale) / b.scale
  b.scale = scale
  queueSave()
}
function wheel(e: WheelEvent) {
  const rect = surface.value!.getBoundingClientRect()
  zoom(e.deltaY < 0 ? 1.1 : 1 / 1.1, e.clientX - rect.left, e.clientY - rect.top)
}
function reset() {
  if (board.value) {
    Object.assign(board.value, { x: 0, y: 0, scale: 1 })
    void save()
  }
}
</script>
<style scoped>
.board-surface {
  height: clamp(320px, 54vh, 680px);
  touch-action: none;
  cursor: grab;
  background-image: radial-gradient(circle, rgb(148 163 184 / 45%) 1px, transparent 1px);
  background-size: 20px 20px;
}
.board-surface:active {
  cursor: grabbing;
}
</style>
