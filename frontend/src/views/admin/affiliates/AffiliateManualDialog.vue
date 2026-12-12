<template>
  <BaseDialog :show="show" :title="t(`admin.affiliates.manual.${kind}Title`)" width="normal" :close-on-escape="!submitting" :show-close-button="!submitting" @close="close">
    <form class="space-y-4" @submit.prevent="submit">
      <p class="text-sm text-gray-500 dark:text-dark-400">{{ t(`admin.affiliates.manual.${kind}Hint`) }}</p>
      <AffiliateUserPicker :key="`inviter-${generation}`" v-model="inviter" input-id="manual-inviter" :label="t('admin.affiliates.manual.inviter')" :disabled="locked" />
      <AffiliateUserPicker :key="`invitee-${generation}`" v-model="invitee" input-id="manual-invitee" :label="t('admin.affiliates.records.invitee')" :disabled="locked" />
      <p v-if="sameUser" class="text-sm text-red-600">{{ t('admin.affiliates.errors.AFFILIATE_RELATIONSHIP_INVALID') }}</p>
      <div v-if="kind === 'rebate'">
        <label for="manual-amount" class="input-label">{{ t('admin.affiliates.manual.amount') }}</label>
        <input id="manual-amount" v-model="amount" type="number" min="0.00000001" max="1000000" step="0.00000001" class="input" :disabled="locked" />
        <p class="input-hint">{{ t('admin.affiliates.manual.amountHint') }}</p>
      </div>
      <div>
        <label for="manual-note" class="input-label">{{ t('admin.affiliates.manual.note') }}</label>
        <textarea id="manual-note" v-model="note" class="input" rows="3" maxlength="500" :disabled="locked" :placeholder="t('admin.affiliates.manual.notePlaceholder')" />
      </div>
      <div v-if="inviter && invitee" class="rounded-lg bg-primary-50 p-3 text-sm dark:bg-primary-900/20" data-test="manual-summary">
        {{ t(kind === 'rebate' ? 'admin.affiliates.manual.rebateSummary' : 'admin.affiliates.manual.bindSummary', { inviter: inviter.email, invitee: invitee.email, amount: amount || '0' }) }}
      </div>
      <p v-if="pendingOperation" class="text-sm text-amber-600">{{ t('admin.affiliates.manual.uncertain') }}</p>
    </form>
    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="submitting" @click="close">{{ t('common.cancel') }}</button>
      <button type="button" class="btn btn-primary" data-test="manual-submit" :disabled="!canSubmit" @click="submit">{{ submitting ? t('common.loading') : t(pendingOperation ? 'admin.affiliates.manual.retry' : 'admin.affiliates.manual.confirm') }}</button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import AffiliateUserPicker from './AffiliateUserPicker.vue'
import { affiliatesAPI, type SimpleUser } from '@/api/admin/affiliates'
import { useAppStore } from '@/stores/app'
import { extractApiErrorCode, extractI18nErrorMessage } from '@/utils/apiError'
import { readManualOperation, saveManualOperation, type ManualKind, type ManualOperation } from './affiliateManualOperation'
const props = defineProps<{ show: boolean; kind: ManualKind }>()
const emit = defineEmits<{ close: []; success: [] }>()
const { t } = useI18n()
const app = useAppStore()
const inviter = ref<SimpleUser | null>(null)
const invitee = ref<SimpleUser | null>(null)
const amount = ref<number | string>('')
const note = ref('')
const submitting = ref(false)
const generation = ref(0)
const pendingOperation = ref<ManualOperation | null>(null)
const locked = computed(() => submitting.value || !!pendingOperation.value)
const sameUser = computed(() => !!inviter.value && inviter.value.id === invitee.value?.id)
const validAmount = computed(() => {
  const n = Number(amount.value)
  return n > 0 && n <= 1000000 && Math.abs(Math.round(n * 1e8) / 1e8 - n) <= 1e-10
})
const canSubmit = computed(() => !submitting.value && (!!pendingOperation.value || (!!inviter.value && !!invitee.value && !sameUser.value && note.value.trim().length > 0 && (props.kind === 'bind' || validAmount.value))))
function close() { if (!submitting.value) emit('close') }
watch(() => props.show, show => {
  if (!show) return
  generation.value++
  const saved = readManualOperation(props.kind)
  pendingOperation.value = saved
  inviter.value = saved?.inviter ?? null
  invitee.value = saved?.invitee ?? null
  amount.value = saved?.payload.amount ?? ''
  note.value = saved?.payload.note ?? ''
}, { immediate: true })
async function submit() {
  if (!canSubmit.value || !inviter.value || !invitee.value) return
  const kind = props.kind
  const operation = pendingOperation.value ?? {
    key: `affiliate-manual-${crypto.randomUUID()}`,
    inviter: { ...inviter.value }, invitee: { ...invitee.value },
    payload: { inviter_id: inviter.value.id, invitee_id: invitee.value.id, amount: kind === 'rebate' ? Number(amount.value) : 0, note: note.value.trim() },
  }
  saveManualOperation(kind, operation)
  submitting.value = true
  try {
    const { replayed } = await affiliatesAPI.applyManualOperation(kind, operation.payload, operation.key)
    saveManualOperation(kind, null)
    pendingOperation.value = null
    app.showSuccess(t(replayed ? 'admin.affiliates.manual.replayed' : `admin.affiliates.manual.${kind}Success`))
    emit('success')
    emit('close')
  } catch (error) {
    const code = extractApiErrorCode(error)
    const status = (error as { status?: number })?.status
    const rejected = ['AFFILIATE_ALREADY_BOUND', 'AFFILIATE_RELATIONSHIP_INVALID', 'AFFILIATE_MANUAL_AMOUNT_INVALID', 'AFFILIATE_ADMIN_NOTE_REQUIRED', 'USER_NOT_FOUND'].includes(code || '')
    if (rejected || (status && status >= 400 && status < 500 && ![408, 409, 429].includes(status))) {
      saveManualOperation(kind, null)
      pendingOperation.value = null
    } else { pendingOperation.value = operation }
    app.showError(extractI18nErrorMessage(error, t, 'admin.affiliates.errors', t('common.error')))
  } finally { submitting.value = false }
}
</script>
