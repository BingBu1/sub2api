<template>
  <Transition name="chat-panel" appear>
    <dialog v-if="open" ref="dialog" class="chat-panel" :class="kind" :aria-label="label"
      @cancel.prevent="close" @click.self="close" @keydown.esc.prevent.stop="close">
      <div ref="surface" class="surface" @scroll.passive="updateFade" @touchstart.passive="begin" @touchend.passive="finish" @touchcancel="start = undefined">
        <button v-if="kind === 'sheet'" type="button" class="grab" :aria-label="t('common.close')" @click="close">
          <span />
        </button>
        <button v-if="kind === 'photo'" type="button" class="dismiss" :aria-label="t('common.close')" @click="close">
          <Icon name="x" />
        </button>
        <div v-if="kind === 'sheet'" ref="options"><slot /></div>
        <slot v-else />
      </div>
      <div v-if="more" class="sheet-fade" aria-hidden="true" />
    </dialog>
  </Transition>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { useResizeObserver } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{ open: boolean; kind: 'drawer' | 'sheet' | 'photo'; label: string }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const dialog = ref<HTMLDialogElement>()
const close = () => emit('close')
const surface = ref<HTMLElement>()
const options = ref<HTMLElement>()
const more = ref(false)
function updateFade() {
  const el = surface.value
  more.value = !!options.value && !!el && el.scrollHeight - el.scrollTop - el.clientHeight > 1
}
useResizeObserver([surface, options], updateFade)
function revealGroup() {
  const el = surface.value
  const selected = options.value?.querySelector<HTMLElement>('[data-chat-groups] [aria-pressed="true"]')
  if (el && selected && selected.offsetTop + selected.offsetHeight > el.clientHeight - 44) {
    el.scrollTop = selected.offsetTop - (el.clientHeight - selected.offsetHeight) / 2
  }
  updateFade()
}
let start: Touch | undefined
function begin(e: TouchEvent) {
  const surface = e.currentTarget as HTMLElement
  start = props.kind === 'sheet' && surface.scrollTop <= 0 && e.touches.length === 1 ? e.touches[0] : undefined
}
function finish(e: TouchEvent) {
  if (!start) return
  const end = e.changedTouches[0]
  const dy = end.clientY - start.clientY
  if (dy > 55 && dy > Math.abs(end.clientX - start.clientX)) close()
  start = undefined
}

// A same-URL history entry lets the phone's back gesture dismiss this layer.
// Only consume it if it is still ours (never navigate back after a route change).
let entry = ''
function onBack() {
  entry = ''
  close()
}
function release() {
  window.removeEventListener('popstate', onBack)
  if (entry && history.state?.chatPanel === entry) history.back()
  entry = ''
}
watch(dialog, el => {
  if (!el) return release()
  el.showModal()
  if (props.kind === 'sheet') revealGroup()
  entry = crypto.randomUUID()
  history.pushState({ ...history.state, chatPanel: entry }, '')
  window.addEventListener('popstate', onBack)
}, { flush: 'post' })
onBeforeUnmount(release)
</script>

<style>
html:has(dialog.chat-panel[open]) { overflow: hidden; overscroll-behavior: none; }
</style>

<style scoped>
.chat-panel {
  position: fixed; inset: 0; margin: 0; padding: 0; width: 100%; height: 100dvh;
  max-width: none; max-height: none; background: rgb(0 0 0 / 30%); color: #111827;
  overscroll-behavior: contain; overflow: hidden; border: none;
}
.chat-panel::backdrop { background: transparent; }
.surface { background: white; overscroll-behavior: contain; }
.drawer .surface {
  display: flex; flex-direction: column; width: 82%; max-width: 26rem; height: 100%; background: #f8f9fb;
  padding: max(20px, env(safe-area-inset-top)) 14px max(18px, env(safe-area-inset-bottom));
  box-shadow: 4px 0 24px rgb(0 0 0 / 12%);
}
.sheet .surface {
  position: absolute; bottom: 0; width: 100%; max-height: 85dvh; overflow-y: auto;
  padding: 0 16px max(22px, env(safe-area-inset-bottom)); border-radius: 22px 22px 0 0;
}
.sheet-fade {
  position: absolute; inset: auto 0 0; height: 44px; pointer-events: none;
  background: linear-gradient(transparent, #fff);
}
.sheet-fade:is(.dark *) { background: linear-gradient(transparent, #141922); }
.chat-panel:is(.dark *) { color: #e5e7eb; background: rgb(0 0 0 / 55%); }
.chat-panel:is(.dark *) .surface { background: #141922; }
.grab { display: grid; width: 100%; height: 44px; place-items: start center; padding-top: 10px; touch-action: none; }
.grab span { width: 36px; height: 5px; border-radius: 9px; background: #acb4c0; }
.photo .surface { display: grid; place-items: center; height: 100%; background: #080a0e; }
.dismiss { position: absolute; right: 10px; top: max(10px, env(safe-area-inset-top)); color: white; background: #111827aa;
  display: grid; place-items: center; width: 44px; height: 44px; border-radius: 50%; }
@media (prefers-reduced-motion: no-preference) {
  .chat-panel-enter-active, .chat-panel-leave-active { transition: opacity 220ms ease; }
  .chat-panel-enter-active .surface, .chat-panel-leave-active .surface { transition: transform 220ms ease; }
  .chat-panel-enter-from, .chat-panel-leave-to { opacity: 0; }
  .drawer:is(.chat-panel-enter-from, .chat-panel-leave-to) .surface { transform: translateX(-100%); }
  .sheet:is(.chat-panel-enter-from, .chat-panel-leave-to) .surface { transform: translateY(100%); }
}
</style>
