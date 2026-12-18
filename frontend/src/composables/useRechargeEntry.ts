import { computed } from 'vue'
import { useAppStore, useAuthStore } from '@/stores'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

export function useRechargeEntry() {
  const app = useAppStore()
  const auth = useAuthStore()
  return computed(() => auth.user?.role === 'user' && !auth.isSimpleMode &&
    isFeatureFlagEnabled(FeatureFlags.payment) && !app.cachedPublicSettings?.payment_balance_disabled)
}
