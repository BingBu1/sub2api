<template>
  <dialog
    ref="businessDialog"
    class="business-dialog"
    :aria-label="t('gateway.contactUs')"
    @click="closeDialogBackdrop"
    @close="resetCopy"
  >
    <button type="button" class="contact-close" autofocus :aria-label="t('gateway.close')" @click="businessDialog?.close()">
      <Icon name="x" size="sm" aria-hidden="true" />
    </button>
    <slot name="intro" />
    <div v-if="contacts.length" class="contact-list">
      <div v-for="(contact, index) in contacts" :key="`${contact.label}-${index}`" class="contact-row">
        <div class="contact-account">
          <p class="contact-label">{{ contact.label }}</p>
          <a v-if="contact.url" :href="contact.url" target="_blank" rel="noopener noreferrer" class="contact-value contact-open">{{ contact.value }}</a>
          <p v-else class="contact-value">{{ contact.value }}</p>
        </div>
        <button
          type="button"
          class="contact-copy"
          :class="{ 'is-copied': copiedIndex === index, 'is-error': failedIndex === index }"
          :aria-label="`${copyButtonLabel(contact, index)} · ${contact.label}`"
          :aria-busy="copyingIndex === index"
          :disabled="copyingIndex !== null"
          @click="copyContact(contact.value, index, $event)"
        >
          <Icon :name="copiedIndex === index ? 'check' : 'copy'" size="sm" aria-hidden="true" />
          <span>{{ copyButtonLabel(contact, index) }}</span>
        </button>
      </div>
      <span class="sr-only" role="status">{{ copyStatus }}</span>
    </div>
    <p v-else class="contact-empty">{{ t('gateway.contactDetailsAreNotConfiguredSignIn') }}</p>
  </dialog>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useClipboard } from '@/composables/useClipboard'
import { sanitizeUrl } from '@/utils/url'
import Icon from '@/components/icons/Icon.vue'

type ContactEntry = { label: string; value: string; copyLabel: string; url?: string }

const props = defineProps<{ contactInfo?: string }>()
const { t } = useI18n()
const businessDialog = ref<HTMLDialogElement | null>(null)
const { copyToClipboard } = useClipboard({ showToast: false })
const copiedIndex = ref<number | null>(null)
const copyingIndex = ref<number | null>(null)
const failedIndex = ref<number | null>(null)
let resetTimer: ReturnType<typeof setTimeout> | undefined
let copyVersion = 0

const contacts = computed<ContactEntry[]>(() => (props.contactInfo || '')
  .split(/\r\n?|\n/)
  .map(line => line.trim())
  .filter(Boolean)
  .map(line => {
    const qq = line.match(/^((?:QQ\s*(?:交流)?群|(?:客服\s*)?QQ))\s*[:：]\s*(\d+)$/i)
    if (qq) {
      const [, label, value] = qq
      return { label, value, copyLabel: label.endsWith('群') ? 'common.copyQQGroup' : 'gateway.copySupportQQ' }
    }
    return { label: t('gateway.contactDetails'), value: line, copyLabel: 'common.copy', url: sanitizeUrl(line) || undefined }
  }))

const copyStatus = computed(() => {
  if (copiedIndex.value !== null) return t('common.copiedToClipboard')
  return failedIndex.value !== null ? t('gateway.contactCopyFailed') : ''
})

function closeDialogBackdrop(event: MouseEvent) {
  const dialog = businessDialog.value
  if (!dialog || event.target !== dialog) return
  const bounds = dialog.getBoundingClientRect()
  if (
    event.clientX < bounds.left ||
    event.clientX > bounds.right ||
    event.clientY < bounds.top ||
    event.clientY > bounds.bottom
  ) dialog.close()
}

function copyButtonLabel(contact: ContactEntry, index: number) {
  if (copiedIndex.value === index) return t('common.copied')
  if (failedIndex.value === index) return t('common.copyFailed')
  return t(contact.copyLabel)
}

async function copyContact(value: string, index: number, event: MouseEvent) {
  if (copyingIndex.value !== null) return
  const button = event.currentTarget instanceof HTMLButtonElement ? event.currentTarget : null
  resetCopy()
  const version = copyVersion
  copyingIndex.value = index
  const success = await copyToClipboard(value, t('common.copiedToClipboard'))
  if (version !== copyVersion) return
  copyingIndex.value = null
  if (success) {
    copiedIndex.value = index
    resetTimer = setTimeout(resetCopy, 3000)
  } else {
    failedIndex.value = index
  }
  await nextTick()
  const dialog = businessDialog.value
  if (dialog?.open && (document.activeElement === document.body || document.activeElement === dialog)) {
    button?.focus({ preventScroll: true })
  }
}

function resetCopy() {
  clearTimeout(resetTimer)
  copyVersion++
  copiedIndex.value = null
  copyingIndex.value = null
  failedIndex.value = null
}

function open() {
  resetCopy()
  if (!businessDialog.value?.open) businessDialog.value?.showModal()
}

watch(() => props.contactInfo, resetCopy)
onBeforeUnmount(resetCopy)
defineExpose({ open })
</script>

<style scoped src="./public-contact-list.css"></style>
