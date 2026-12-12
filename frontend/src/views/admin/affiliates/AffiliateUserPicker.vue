<template>
  <div>
    <label :for="inputId" class="input-label">{{ label }}</label>
    <div v-if="modelValue" class="flex items-center justify-between gap-2 rounded-lg border p-3 dark:border-dark-600">
      <span class="break-all text-sm">{{ modelValue.email }} · {{ modelValue.username }} (#{{ modelValue.id }})</span>
      <button type="button" class="btn btn-secondary shrink-0 whitespace-nowrap" :disabled="disabled" @click="clear">{{ t('admin.affiliates.withdraw.changeUser') }}</button>
    </div>
    <template v-else>
      <input :id="inputId" v-model="query" class="input" :disabled="disabled" :placeholder="t('admin.affiliates.withdraw.userPlaceholder')" autocomplete="off" @input="search" />
      <p v-if="loading" class="input-hint">{{ t('common.loading') }}</p>
      <div v-if="results.length" class="mt-1 max-h-48 overflow-y-auto rounded-lg border dark:border-dark-600">
        <button v-for="user in results" :key="user.id" type="button" class="block w-full p-3 text-left text-sm hover:bg-gray-100 dark:hover:bg-dark-700" :disabled="disabled" @click="select(user)">
          {{ user.email }} · {{ user.username }} (#{{ user.id }})
        </button>
      </div>
      <p v-else-if="searched && !loading" class="input-hint">{{ t('admin.affiliates.withdraw.noUserFound') }}</p>
    </template>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { affiliatesAPI, type SimpleUser } from '@/api/admin/affiliates'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
defineProps<{ modelValue: SimpleUser | null; label: string; inputId: string; disabled?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: SimpleUser | null] }>()
const { t } = useI18n()
const app = useAppStore()
const query = ref('')
const results = ref<SimpleUser[]>([])
const loading = ref(false)
const searched = ref(false)
let seq = 0
let timer: ReturnType<typeof setTimeout> | undefined
function cancel() { seq++; clearTimeout(timer); loading.value = false }
function search() {
  cancel()
  results.value = []; searched.value = false
  const text = query.value.trim()
  if (!text) return
  const request = seq
  loading.value = true
  timer = setTimeout(async () => {
    try {
      const users = await affiliatesAPI.lookupUsers(text)
      if (request !== seq) return
      results.value = users; searched.value = true
    } catch (error) {
      if (request === seq) app.showError(extractI18nErrorMessage(error, t, 'admin.affiliates.errors', t('common.error')))
    } finally { if (request === seq) loading.value = false }
  }, 250)
}
function select(user: SimpleUser) { cancel(); results.value = []; emit('update:modelValue', user) }
function clear() { cancel(); query.value = ''; results.value = []; searched.value = false; emit('update:modelValue', null) }
onBeforeUnmount(cancel)
</script>
