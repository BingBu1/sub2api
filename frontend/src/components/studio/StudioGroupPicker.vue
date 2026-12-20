<template>
  <div class="grid min-w-0 gap-1 text-xs text-gray-500 dark:text-gray-400">
    <slot :groups="groups" :selected="groupId" :choose="choose" :placeholder="placeholder" :resolving="resolving" :failure="failure" :retry="retrySelection">
      <div class="flex items-center justify-between gap-2">
        <label :for="id">{{ t(mode === 'image' ? 'studio.imageGroupLabel' : 'studio.modelGroupLabel') }}</label>
        <RouterLink v-if="mode === 'image'" class="text-primary-600 underline dark:text-primary-400" to="/keys">{{ t('studio.manageKeys') }}</RouterLink>
      </div>
      <select :id="id" v-model="groupId" class="input w-full" :disabled="disabled || loading || !groups.length" :aria-busy="resolving">
        <option disabled :value="undefined">{{ placeholder }}</option>
        <option v-for="group in groups" :key="group.id" :value="group.id">{{ group.name }}</option>
      </select>
    </slot>
    <span v-if="resolving" role="status">{{ t('studio.preparingKey') }}</span>
    <div v-if="failure" role="alert" class="break-words text-red-600 dark:text-red-400">
      {{ failure }}
      <button type="button" class="underline" @click="retry++">{{ t('studio.tryAgain') }}</button>
      <RouterLink v-if="groupId != null" class="ml-2 underline" to="/keys">{{ t('studio.createKeyManually') }}</RouterLink>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import type { ApiKey } from '@/types'
import { initialGroup, resolveStudioKey, studioGroups, type StudioGroup, type StudioMode } from './studioGroup'

const props = defineProps<{ owner: number; mode: StudioMode; disabled: boolean }>()
const emit = defineEmits<{ select: [key: ApiKey | undefined]; catalog: [group?: StudioGroup] }>()
const auth = useAuthStore()
const { t } = useI18n()
const id = useId()
const groups = ref<StudioGroup[]>([])
const groupId = ref<number>()
let disposed = false
onBeforeUnmount(() => { disposed = true })

// A catalog selection is not a credential. Only the send/generate action calls
// this, so merely opening the picker or switching groups never creates keys.
async function acquire() {
  const group = groups.value.find(item => item.id === groupId.value)
  if (!group || groupId.value !== group.id || disposed) return
  failure.value = ''
  resolving.value = true
  try {
    const key = await resolveStudioKey(props.owner, group, () => disposed ? undefined : auth.user?.id)
    if (!disposed && auth.user?.id === props.owner && groupId.value === group.id) {
      const selected = { ...key, group }
      emit('select', selected)
      return selected
    }
  } catch (e) {
    failure.value = (e as Error)?.message || t('studio.error')
  } finally {
    resolving.value = false
  }
}
defineExpose({ acquire })
const failure = ref('')
const loading = ref(true)
const resolving = ref(false)
const retry = ref(0)
function choose(value: number) {
  if (!props.disabled && !loading.value && !resolving.value) groupId.value = value
}
function retrySelection() { retry.value++ }
const placeholder = computed(() => {
  if (loading.value) return t('studio.loading')
  if (!groups.value.length) return t('studio.noGroup')
  return t(props.mode === 'image' ? 'studio.selectImageGroup' : 'studio.selectModelGroup')
})

watch([groupId, retry], async ([value, attempt], previous, cleanup) => {
  let stale = false
  cleanup(() => { stale = true })
  emit('select', undefined)
  failure.value = ''
  const group = groups.value.find(item => item.id === value)
  emit('catalog', undefined)
  loading.value = !group
  resolving.value = !!group
  try {
    if (!group) {
      const result = await studioGroups(props.mode)
      if (!stale) {
        groups.value = result
        groupId.value = initialGroup(result, props.mode, groupId.value)?.id
      }
      return
    }
    // Keep the selected group available for model discovery without creating a
    // credential. A retry after a send-time failure explicitly calls acquire.
    emit('catalog', group)
    loading.value = false
    resolving.value = false
    if (attempt > (previous?.[1] ?? 0)) await acquire()
  } catch (e) {
    const message = (e as { message?: string })?.message
    if (!stale) failure.value = message || t('studio.error')
  } finally {
    if (!stale) loading.value = resolving.value = false
  }
}, { immediate: true })
</script>
