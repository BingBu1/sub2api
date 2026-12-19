import { computed, ref } from 'vue'
import { getAvailable } from '@/api/groups'
import { useAuthStore } from '@/stores/auth'
import type { ApiKey } from '@/types'

const loaded = ref(false)
const loading = ref(false)
const hasAllowedBatchGroup = ref(false)
let pendingLoad: Promise<boolean> | null = null
const accessOwner = ref<number>()

// A key is usable for batch images only while both the key and its group are active.
// Keys bound to a disabled group are rejected by the gateway with GROUP_DISABLED (403).
export function keyAllowsBatchImage(key: ApiKey): boolean {
  return (
    key.status === 'active' &&
    key.group?.platform === 'gemini' &&
    key.group?.allow_batch_image_generation === true &&
    key.group?.status !== 'inactive'
  )
}

async function loadBatchImageAccess(force = false): Promise<boolean> {
  const authStore = useAuthStore()
  const owner = authStore.user?.id
  if (accessOwner.value !== owner || !authStore.isAuthenticated || authStore.isSimpleMode) {
    accessOwner.value = owner
    loaded.value = loading.value = hasAllowedBatchGroup.value = false
    pendingLoad = null
  }
  if (!owner || !authStore.isAuthenticated || authStore.isSimpleMode) return false
  if (pendingLoad) return pendingLoad
  if (loaded.value && !force) return hasAllowedBatchGroup.value

  loading.value = true
  const request = getAvailable()
    .then(groups => {
      if (pendingLoad !== request) return false
      hasAllowedBatchGroup.value = groups.some(group => group.status === 'active' && group.allow_batch_image_generation === true)
      loaded.value = true
      return hasAllowedBatchGroup.value
    })
    .catch(() => {
      if (pendingLoad === request) loaded.value = hasAllowedBatchGroup.value = false
      return false
    })
    .finally(() => {
      if (pendingLoad === request) {
        loading.value = false
        pendingLoad = null
      }
    })
  pendingLoad = request
  return request
}

export function useBatchImageAccess() {
  const auth = useAuthStore()
  const canUseBatchImage = computed(() => auth.isAuthenticated && !auth.isSimpleMode &&
    auth.user?.id === accessOwner.value && hasAllowedBatchGroup.value)

  return {
    canUseBatchImage,
    batchImageAccessLoaded: computed(() => loaded.value),
    batchImageAccessLoading: computed(() => loading.value),
    refreshBatchImageAccess: loadBatchImageAccess,
  }
}
