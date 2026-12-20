<template>
  <dl class="mt-2 grid grid-cols-2 gap-x-4 gap-y-1 text-xs sm:flex sm:flex-wrap sm:gap-x-6" data-testid="window-metrics" :aria-label="t('channelMonitorV3.metrics.window')">
    <div v-for="(value, label) in values" :key="label" class="flex items-baseline justify-between gap-2">
      <dt class="text-gray-500 dark:text-gray-400">{{ t(`channelMonitorV3.metrics.${label}`) }}</dt>
      <dd class="font-medium tabular-nums text-gray-800 dark:text-gray-100">{{ value }}</dd>
    </div>
  </dl>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonitorV3ComponentStatus } from '@/api/channelMonitorV3'
import { formatMonitorV3Rate, formatMonitorV3Seconds } from './monitorV3'

const props = defineProps<{ item: MonitorV3ComponentStatus }>()
const { t } = useI18n()
const seconds = (ms?: number | null) => ms == null ? '—' : t('channelMonitorV3.tooltip.seconds', { value: formatMonitorV3Seconds(ms) })
const values = computed(() => ({
  cache: formatMonitorV3Rate(props.item.cache_rate),
  health: props.item.health_score == null ? '—' : Math.round(props.item.health_score) + '/100',
  average: seconds(props.item.ttft_avg_ms),
  p90: seconds(props.item.ttft_p90_ms),
}))
</script>
