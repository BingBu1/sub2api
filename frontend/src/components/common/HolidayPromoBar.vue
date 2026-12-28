<template>
  <div v-if="visible" data-testid="newyear-promo-bar" :class="['holiday-promo-bar', `holiday-promo-bar--${variant}`]">
    <span class="holiday-promo-bar__text">
      <span class="hidden sm:inline">{{ t(variant === 'guest' ? 'gateway.newYear.guestBar' : 'gateway.newYear.userBar') }}</span>
      <span class="sm:hidden">{{ t(variant === 'guest' ? 'gateway.newYear.guestBarShort' : 'gateway.newYear.userBarShort') }}</span>
    </span>
    <div class="holiday-promo-bar__actions">
      <RouterLink v-if="variant === 'guest'" to="/register" class="holiday-promo-bar__cta">
        <span class="hidden sm:inline">{{ t('gateway.newYear.guestCta') }}</span>
        <span class="sm:hidden">{{ t('gateway.newYear.guestCtaShort') }}</span>
      </RouterLink>
      <template v-else>
        <RouterLink to="/purchase" class="holiday-promo-bar__cta">{{ t('gateway.newYear.userCta') }} →</RouterLink>
        <RouterLink to="/affiliate" class="holiday-promo-bar__cta">{{ t('affiliate.inviteLink') }}</RouterLink>
        <button type="button" class="holiday-promo-bar__close" aria-label="Close" @click="dismiss">×</button>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'

const props = defineProps<{ variant: 'guest' | 'user' }>()
const PROMO_START = new Date('2026-12-28T00:00:00+08:00').getTime()
const PROMO_END = new Date('2027-01-11T23:59:59+08:00').getTime()
const DISMISSED_KEY = 'zipkiwi.newyear.promo.dismissed.2027'
const now = ref<number | null>(null)
const dismissed = ref(false)
const { t } = useI18n()

onMounted(() => {
  now.value = Date.now()
  dismissed.value = props.variant === 'user' && localStorage.getItem(DISMISSED_KEY) === '1'
})

const visible = computed(() => now.value !== null && now.value >= PROMO_START && now.value <= PROMO_END && !(props.variant === 'user' && dismissed.value))

function dismiss() {
  dismissed.value = true
  localStorage.setItem(DISMISSED_KEY, '1')
}
</script>

<style scoped>
.holiday-promo-bar { position: relative; z-index: 10; display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 36px; padding: 6px 16px; color: #fff; font-size: 12.5px; line-height: 1.35; }
.holiday-promo-bar--guest,
.holiday-promo-bar--user { background: linear-gradient(100deg, #b42318, #d92d20); }
.holiday-promo-bar__text { min-width: 0; }
.holiday-promo-bar__actions { display: flex; flex-shrink: 0; align-items: center; gap: 10px; }
.holiday-promo-bar__cta { border-radius: 999px; background: rgba(255,255,255,.16); padding: 4px 10px; color: #fff; font-weight: 700; text-decoration: none; white-space: nowrap; }
.holiday-promo-bar__cta:hover { background: rgba(255,255,255,.26); }
.holiday-promo-bar__close { border: 0; background: transparent; color: #fff; cursor: pointer; font-size: 20px; line-height: 1; opacity: .8; padding: 0 2px; }
@media (max-width: 640px) {
  .holiday-promo-bar { gap: 8px; padding: 6px 10px; }
  .holiday-promo-bar__cta { padding: 4px 9px; }
  .holiday-promo-bar--user .holiday-promo-bar__text { text-wrap: balance; }
  .holiday-promo-bar--user .holiday-promo-bar__actions { gap: 6px; }
}
</style>
