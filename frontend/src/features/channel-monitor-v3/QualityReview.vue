<template>
  <section class="card min-w-0 max-w-full !rounded-2xl p-5 text-sm text-gray-800 dark:text-gray-100">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div class="min-w-0 flex-1">
        <h3 class="text-base font-semibold">{{ q('title') }}</h3>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ q('note') }}</p>
      </div>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="toggle">{{ q(open ? 'close' : 'open') }}</button>
    </header>
    <p v-if="error" role="alert" class="mt-3 text-red-600 dark:text-red-400">{{ q(error) }}</p>
    <div v-if="open && report" class="mt-4 min-w-0 space-y-4">
      <details class="rounded-xl bg-gray-50 p-3 dark:bg-dark-900/50">
        <summary class="cursor-pointer font-medium">{{ q('rules') }}</summary>
        <form class="mt-3 space-y-3" @submit.prevent="save">
          <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
            <label v-for="key in fields" :key="key" class="text-xs">{{ q(key) }}
              <input v-model.number="report.rules[key]" type="number" required min="0" :step="integers.has(key) ? 1 : 'any'" class="input mt-1 w-full" />
            </label>
          </div>
          <label class="block text-xs">{{ q('context_limits') }}
            <textarea v-model="limits" class="input mt-1 w-full font-mono" rows="2" />
          </label>
          <button class="btn btn-primary btn-sm" :disabled="busy">{{ q('save') }}</button>
          <span v-if="saved" class="ml-2 text-xs" role="status">{{ q('saved') }}</span>
        </form>
      </details>
      <p class="text-xs text-gray-500 dark:text-gray-400">{{ report.through ? q('through') + ' ' + date(report.through) : q('pending') }}</p>
      <p v-if="report.through && !report.items.length">{{ q('empty') }}</p>
      <template v-if="report.items.length">
        <h4 class="font-semibold">{{ q('details') }} · {{ alerts.length }}</h4>
        <p v-if="!alerts.length">{{ q('none') }}</p>
        <div v-else class="max-h-96 overflow-auto">
          <table class="w-full whitespace-nowrap text-left text-xs tabular-nums">
            <thead><tr><th v-for="key in ['time','group','account','reason','value','count']" :key="key">{{ q(key) }}</th></tr></thead>
            <tbody><tr v-for="{item, code, entry} in alerts" :key="JSON.stringify([item.group_id,item.model,item.account_id,code])">
              <td>{{ date(entry.at) }}</td><td>{{ item.group_name }} / {{ item.model }}</td>
              <td>{{ item.account_name }} #{{ item.account_id }}</td><td>{{ q('reasonCode.' + code) }}</td>
              <td>{{ number(entry.value) }} / {{ number(entry.reference) }}</td><td>{{ entry.count }}</td>
            </tr></tbody>
          </table>
        </div>
        <h4 class="font-semibold">{{ q('summary') }}</h4>
        <div class="max-h-80 overflow-auto">
          <table class="w-full whitespace-nowrap text-left text-xs tabular-nums">
            <thead><tr><th v-for="key in ['group','samples','routed','mapped','different','unexpected','missing','checked']" :key="key">{{ q(key) }}</th></tr></thead>
            <tbody><tr v-for="[key, row] in totals" :key="key">
              <td>{{ row.group_name }} / {{ row.model }}</td><td>{{ row.samples }}</td>
              <td>{{ rate(row.routed, row.samples) }}</td><td>{{ row.mapped }}</td><td>{{ rate(row.different, row.declared) }}</td>
              <td>{{ rate(row.unexpected, row.declared) }}</td><td>{{ rate(row.missing, row.text) }}</td><td>{{ row.checked }} / {{ row.samples }}</td>
            </tr></tbody>
          </table>
        </div>
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ q('hint') }}</p>
      </template>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getQualityReport, saveQualityRules, type QualityReport, type QualityItem } from '@/api/channelMonitorV3'
import { formatMonitorV3Rate } from './monitorV3'
const { t } = useI18n()
const q = (key: string) => t('channelMonitorV3.quality.' + key)
const fields = ['min_samples', 'mismatch_pct', 'missing_pct', 'min_baseline', 'cost_factor', 'min_output', 'min_tps', 'max_tps', 'tolerance_pct', 'usd_to_cny'] as const
const integers = new Set(['min_samples', 'min_baseline', 'min_output'])
const report = ref<QualityReport>()
const open = ref(false)
const busy = ref(false)
const saved = ref(false)
const error = ref('')
const limits = ref('')
const number = (v: number) => Number(v.toPrecision(6))
const date = (v: string) => new Date(v).toLocaleString()
const rate = (n: number, d: number) => formatMonitorV3Rate(d ? n / d : null)
const alerts = computed(() => (report.value?.items ?? []).flatMap(item =>
  Object.entries(item.findings).map(([code, entry]) => ({ item, code, entry })),
).sort((a, b) => Date.parse(b.entry.at) - Date.parse(a.entry.at)))
const totals = computed(() => {
  const rows = new Map<string, QualityItem>()
  for (const item of report.value?.items ?? []) {
    const key = JSON.stringify([item.group_id, item.model])
    const row = rows.get(key)
    if (!row) rows.set(key, { ...item })
    else for (const k of ['samples', 'declared', 'routed', 'mapped', 'different', 'unexpected', 'missing', 'text', 'checked'] as const) row[k] += item[k]
  }
  return rows
})
async function toggle() {
  if (open.value) { open.value = false; return }
  busy.value = true
  error.value = ''
  saved.value = false
  try {
    report.value = await getQualityReport()
    limits.value = Object.entries(report.value.rules.context_limits || {}).map(([k,v]) => k + '=' + v).join('\n')
    open.value = true
  } catch { error.value = 'failed' } finally { busy.value = false }
}
async function save() {
  if (!report.value) return
  saved.value = false
  error.value = ''
  const entries: Record<string, number> = Object.create(null)
  for (const line of limits.value.split('\n').map(s => s.trim()).filter(Boolean)) {
    const i = line.lastIndexOf('=')
    const name = line.slice(0, i).trim()
    const n = Number(line.slice(i + 1))
    if (i < 1 || !name || name in entries || !Number.isSafeInteger(n) || n <= 0) { error.value = 'invalid'; return }
    entries[name] = n
  }
  busy.value = true
  try {
    report.value.rules = await saveQualityRules({ ...report.value.rules, context_limits: entries })
    saved.value = true
  } catch (err) {
    error.value = (err as { status?: number })?.status === 400 ? 'invalid' : 'failed'
  } finally { busy.value = false }
}
</script>

<style scoped>
th, td { @apply border-b border-gray-100 px-3 py-2.5 dark:border-dark-700; }
th { @apply sticky top-0 bg-gray-50 font-medium text-gray-600 dark:bg-dark-800 dark:text-gray-300; }
</style>
