<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useId } from 'vue'
import { onClickOutside } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import type { CustomEndpoint } from '@/types'
import { useEndpointLatency } from './useEndpointLatency'

const props = defineProps<{
  apiBaseUrl: string
  customEndpoints: CustomEndpoint[]
}>()

const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const panelId = useId()
const picker = ref<HTMLElement>()
const toggle = ref<HTMLButtonElement>()
const open = ref(false)
const withV1 = ref(false)
const selectedId = ref('')
const copied = ref('')
let resetTimer: number | undefined

// CustomEndpoint has no status field. Only explicit status labels disable a configured URL.
const pendingStatus = /^(待评估|未启用|未上线|已停用|已禁用|停用|禁用|pending|disabled|inactive|coming soon)$/i
const entries = computed(() => {
  const items = props.customEndpoints.map(({ name, endpoint, description }, index) => {
    const url = endpoint?.trim() || ''
    const label = description?.trim() || ''
    const markedPending = pendingStatus.test(label)
    return {
      id: index + ':' + url,
      name: name?.trim() || url || t('keys.endpoints.pending'),
      url,
      tag: !url && !markedPending ? t('keys.endpoints.pending') : label,
      disabled: !url || markedPending,
      isDefault: false
    }
  })
  const base = props.apiBaseUrl.trim()
  if (base) {
    items.unshift({
      id: 'default',
      name: t('keys.endpoints.defaultName'),
      url: /^https?:\/\/[^/?#]+$/i.test(base) ? base + '/' : base,
      tag: t('keys.endpoints.default'),
      disabled: false,
      isDefault: true
    })
  }
  return items
})

const available = computed(() => entries.value.filter(item => !item.disabled))
const current = computed(() => available.value.find(item => item.id === selectedId.value) ?? available.value[0])
const { results, testing, ranking, progress, runTest } = useEndpointLatency(
  computed(() => available.value.map(item => item.url))
)

function displayUrl(url: string) {
  if (!url || !withV1.value) return url
  const root = url.replace(/\/+$/, '')
  return root.endsWith('/v1') ? root : root + '/v1'
}

const currentUrl = computed(() => displayUrl(current.value?.url || ''))
const barCopied = computed(() => copied.value === 'bar:' + currentUrl.value)

function copyLabel(url: string) {
  return t('keys.endpoints.copyUrl', { url })
}

async function copy(url: string, id: string) {
  if (!await copyToClipboard(url, t('keys.endpoints.copied'))) return
  copied.value = id + ':' + url
  window.clearTimeout(resetTimer)
  resetTimer = window.setTimeout(() => { copied.value = '' }, 1300)
}
onBeforeUnmount(() => window.clearTimeout(resetTimer))

onClickOutside(picker, () => { open.value = false })

function onFocusOut(event: FocusEvent) {
  if (event.relatedTarget instanceof Node && !picker.value?.contains(event.relatedTarget)) {
    open.value = false
  }
}

function close() {
  open.value = false
  toggle.value?.focus()
}
</script>

<template>
  <div v-if="entries.length" ref="picker" class="endpoint-picker" @keydown.esc="close" @focusout="onFocusOut">
    <div class="endpoint-bar" :class="{ expanded: open }" @click="open = !open">
      <span class="bar-label">{{ t('keys.endpoints.baseUrlTitle') }}</span>
      <span class="tag bar-tag" :title="current?.name">
        {{ current ? (current.isDefault ? current.tag : current.name) : t('keys.endpoints.pending') }}
      </span>
      <template v-if="current">
        <span class="separator" aria-hidden="true" />
        <button
          type="button"
          class="bar-copy"
          :aria-label="barCopied ? t('keys.endpoints.copiedHint') : copyLabel(currentUrl)"
          :title="currentUrl"
          @click.stop="copy(currentUrl, 'bar')"
        >
          <code class="truncate">{{ currentUrl }}</code>
          <Icon
            :name="barCopied ? 'check' : 'copy'"
            :class="{ done: barCopied }"
            class="shrink-0" size="sm" :stroke-width="2" aria-hidden="true"
          />
        </button>
        <span class="separator" aria-hidden="true" />
      </template>
      <button
        ref="toggle"
        type="button"
        class="primary toggle"
        :aria-expanded="open"
        :aria-controls="panelId"
        @click.stop="open = !open"
      >
        {{ open ? t('keys.endpoints.collapse') : t('keys.endpoints.switchTest') }}
        <Icon name="chevronDown" size="xs" :stroke-width="2.4" aria-hidden="true" />
      </button>
    </div>

    <section v-if="open" :id="panelId" class="endpoint-panel" :aria-label="t('keys.endpoints.chooseTitle')">
      <div class="panel-head">
        <div>
          <h3 class="text-[13px] font-semibold">{{ t('keys.endpoints.chooseTitle') }}</h3>
          <p class="muted mt-px">{{ t('keys.endpoints.chooseSubtitle') }}</p>
        </div>
        <div class="formats" role="group" :aria-label="t('keys.endpoints.format')">
          <button type="button" :aria-pressed="!withV1" @click="withV1 = false">
            {{ t('keys.endpoints.rootFormat') }}
          </button>
          <button type="button" :aria-pressed="withV1" @click="withV1 = true">
            {{ t('keys.endpoints.v1Format') }}
          </button>
        </div>
      </div>

      <div class="options" role="radiogroup" :aria-label="t('keys.endpoints.chooseTitle')">
        <div
          v-for="item in entries"
          :key="item.id"
          class="option"
          :class="{ active: item === current, pending: item.disabled }"
        >
          <input
            type="radio"
            role="radio"
            :name="panelId"
            :value="item.id"
            :disabled="item.disabled"
            :aria-disabled="item.disabled"
            :checked="item === current"
            :aria-checked="item === current"
            :aria-label="[item.name, item.tag, displayUrl(item.url)].join(' ')"
            :title="[item.name, item.tag, displayUrl(item.url)].filter(Boolean).join(' · ')"
            @change="selectedId = item.id"
            @keydown.enter.prevent="!item.disabled && (selectedId = item.id)"
          />
          <span aria-hidden="true" class="dot" />
          <div class="min-w-0">
            <div class="flex items-center gap-1.5">
              <span class="truncate font-semibold">{{ item.name }}</span>
              <span v-if="item === current || item.tag" class="tag" :class="{ custom: !item.isDefault && item !== current }">
                {{ item === current ? t('keys.endpoints.inUse') : item.tag }}
              </span>
            </div>
            <div class="option-url">
              <code class="truncate">{{ displayUrl(item.url) || '—' }}</code>
              <button
                v-if="!item.disabled"
                type="button"
                class="row-copy"
                :aria-label="copyLabel(displayUrl(item.url))"
                @click="copy(displayUrl(item.url), item.id)"
              >
                <Icon
                  :name="copied === item.id + ':' + displayUrl(item.url) ? 'check' : 'copy'"
                  :class="{ done: copied === item.id + ':' + displayUrl(item.url) }"
                  size="xs" :stroke-width="2" aria-hidden="true"
                />
              </button>
            </div>
          </div>
          <div class="latency" aria-live="polite">
            <span v-if="item.disabled">—</span>
            <span v-else-if="results.get(item.url) === 'failed'">{{ t('keys.endpoints.failed') }}</span>
            <template v-else-if="results.has(item.url)">
              <strong>{{ results.get(item.url) }}<small>ms</small></strong>
              <div v-if="!testing && ranking.fastest === item.url" class="fastest">
                {{ t('keys.endpoints.fastest') }}
              </div>
            </template>
            <span v-else>{{ testing ? t('keys.endpoints.testing') : '—' }}</span>
          </div>
          <div class="track" aria-hidden="true">
            <span :style="{ width: (item.disabled ? 0 : progress(item.url)) + '%' }" />
          </div>
        </div>
      </div>

      <div class="panel-foot">
        <button type="button" class="primary test" :disabled="testing || !current" @click="runTest">
          <span v-if="testing" class="spinner" aria-hidden="true" />
          <Icon v-else name="bolt" size="xs" :stroke-width="2" aria-hidden="true" />
          {{ testing ? t('keys.endpoints.testing') : results.size ? t('keys.endpoints.retest') : t('keys.endpoints.testNow') }}
        </button>
        <p class="muted">{{ t('keys.endpoints.testNote') }}</p>
      </div>
    </section>
  </div>
</template>

<style scoped>
.endpoint-picker {
  container-type: inline-size;
  @apply relative z-20 min-w-0 text-[12.5px] text-gray-900 dark:text-gray-100;
}
button:focus-visible, .option:has(input:focus-visible) {
  @apply outline outline-2 outline-offset-2 outline-primary-500 dark:outline-primary-300;
}
.endpoint-bar {
  @apply inline-flex min-h-[38px] max-w-full cursor-pointer items-center gap-2.5 rounded-[10px] border border-primary-200 bg-white pl-3 pr-1 align-top ring-[3px] ring-primary-500/[.06] dark:border-primary-700 dark:bg-dark-800 dark:ring-primary-400/10;
}
.endpoint-bar:hover, .endpoint-bar.expanded {
  @apply border-primary-500 ring-primary-500/[.14] dark:border-primary-400 dark:ring-primary-400/20;
}
.endpoint-bar.expanded, .option.active {
  @apply bg-primary-50 dark:bg-primary-900;
}
.bar-label, .muted, .option-url, .latency {
  @apply text-gray-500 dark:text-dark-300;
}
.bar-label {
  @apply whitespace-nowrap;
}
.tag {
  @apply max-w-[50%] truncate rounded bg-primary-50 px-1.5 text-[10.5px] font-medium leading-[17px] text-primary-600 dark:bg-primary-900 dark:text-primary-300;
}
.bar-tag {
  @apply max-w-[10rem] text-[11px] leading-[19px];
}
.separator {
  @apply h-3.5 w-px shrink-0 bg-gray-200 dark:bg-dark-600;
}
.bar-copy {
  @apply flex min-w-0 items-center gap-3 rounded py-1 pr-1 text-left;
}
.bar-copy svg, .row-copy {
  @apply text-gray-500 dark:text-dark-400;
}
.bar-copy:hover code {
  @apply underline decoration-dashed underline-offset-2;
}
.bar-copy:hover svg, .row-copy:hover, .fastest {
  @apply text-primary-500 dark:text-primary-300;
}
.endpoint-picker button svg.done {
  @apply text-green-700 dark:text-green-400;
}
.primary {
  @apply inline-flex h-[30px] shrink-0 items-center justify-center gap-1 whitespace-nowrap rounded-lg bg-primary-500 px-2.5 text-xs font-semibold text-white shadow-[0_2px_5px_-1px_rgb(49_94_208_/_0.45)] enabled:hover:brightness-110 disabled:cursor-default disabled:opacity-60;
}
.toggle svg {
  @apply motion-safe:transition-transform;
}
.expanded .toggle svg {
  @apply rotate-180;
}
.endpoint-panel {
  @apply absolute left-0 top-full mt-2 w-[420px] rounded-xl border border-gray-200 bg-white dark:border-dark-700 dark:bg-dark-800;
  max-width: calc(100% - 44px);
  box-shadow: 0 14px 36px -20px rgb(15 23 42 / .35), 0 2px 6px -2px rgb(15 23 42 / .08);
}
.panel-head {
  @apply flex items-center justify-between gap-2 px-3 pb-2 pt-[11px] pl-3.5;
}
.muted {
  @apply text-[11px] leading-[1.45];
}
.formats {
  @apply inline-flex shrink-0 gap-px rounded-lg border border-gray-200 bg-slate-50 p-0.5 text-[11px] text-gray-500 dark:border-dark-600 dark:bg-dark-900 dark:text-dark-300;
}
.formats button {
  @apply whitespace-nowrap rounded-md px-2 py-[3px];
}
.formats button[aria-pressed="true"] {
  @apply bg-white font-semibold text-gray-900 shadow-sm dark:bg-dark-700 dark:text-gray-100;
}
.options {
  @apply overflow-y-auto p-1.5 pt-1;
  max-height: 42vh;
}
@media (min-width: 1024px) {
  .options { max-height: clamp(84px, 100dvh - 420px, 42vh); }
}
.option {
  @apply relative grid items-start gap-x-2 rounded-lg px-2 pb-[9px] pt-2;
  grid-template-columns: 18px minmax(0, 1fr) auto;
}
.option:not(.active, .pending):hover {
  @apply bg-slate-50 dark:bg-dark-700;
}
.option input {
  @apply absolute inset-0 h-full w-full cursor-pointer opacity-0 disabled:cursor-not-allowed;
}
.dot {
  @apply mt-0.5 grid h-[15px] w-[15px] place-items-center rounded-full border-[1.5px] border-gray-400;
}
.active .dot {
  @apply border-primary-500 dark:border-primary-400;
}
.active .dot::after {
  content: '';
  @apply h-[7px] w-[7px] rounded-full bg-primary-500 dark:bg-primary-400;
}
.tag.custom {
  @apply border border-amber-200 bg-amber-50 text-amber-800 dark:border-amber-700 dark:bg-amber-900/30 dark:text-amber-300;
}
.pending, .pending .option-url, .pending .tag {
  @apply text-gray-400 dark:text-dark-400;
}
.pending .dot {
  @apply border-dashed;
}
.pending .tag {
  @apply border-gray-200 bg-transparent dark:border-dark-600 dark:bg-transparent;
}
.option-url {
  @apply mt-px flex min-h-[22px] items-center gap-1 text-[11.5px];
}
.row-copy {
  @apply relative grid h-[22px] w-[22px] shrink-0 place-items-center rounded hover:bg-white dark:hover:bg-dark-700;
}
.latency {
  @apply min-w-[54px] pt-px text-right text-[11.5px];
}
.latency strong {
  @apply font-mono text-[12.5px] font-semibold tabular-nums text-gray-900 dark:text-gray-100;
}
.latency small {
  @apply ml-0.5 text-[10px] font-normal text-gray-500 dark:text-dark-300;
}
.fastest {
  @apply text-[10.5px] leading-tight;
}
.track {
  @apply col-start-2 col-end-4 mt-1.5 h-[3px] overflow-hidden rounded bg-primary-100 dark:bg-dark-700;
}
.track span {
  @apply block h-full rounded bg-primary-500 motion-safe:transition-[width] motion-safe:duration-500 dark:bg-primary-400;
}
.panel-foot {
  @apply flex items-center gap-2 border-t border-gray-100 px-3 pb-[11px] pt-2 dark:border-dark-700;
}
.test {
  @apply bg-gradient-to-r from-primary-500 to-primary-600 px-3;
}
.spinner {
  @apply h-3 w-3 rounded-full border-2 border-white/40 border-t-white motion-safe:animate-spin;
}
@container (max-width: 620px) {
  .endpoint-bar {
    @apply grid w-full gap-x-2 gap-y-0.5 py-1;
    grid-template-columns: auto minmax(0, 1fr) auto;
  }
  .bar-tag {
    @apply max-w-full justify-self-start;
  }
  .separator { display: none; }
  .bar-copy {
    @apply col-span-3 row-start-2 justify-self-start py-0.5;
    max-width: 100%;
  }
  .toggle {
    @apply col-start-3 row-start-1;
  }
}
@container (max-width: 435px) {
  .panel-head {
    @apply flex-wrap gap-y-1.5;
  }
  .option { grid-template-columns: 15px minmax(0, 1fr) auto; }
  .latency { min-width: 0; }
  .panel-foot { @apply flex-wrap; }
  .panel-foot p { flex: 1 1 145px; }
}
</style>
