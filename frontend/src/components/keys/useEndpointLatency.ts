import { computed, onBeforeUnmount, ref, watch, type ComputedRef } from 'vue'

type Result = number | 'failed'

export function useEndpointLatency(urls: ComputedRef<string[]>) {
  const results = ref(new Map<string, Result>())
  const testing = ref(false)
  const controllers = new Set<AbortController>()

  const ranking = computed(() => {
    let fastest = ''
    let min = Infinity
    let max = 0
    for (const [url, ms] of results.value) {
      if (typeof ms !== 'number') continue
      max = Math.max(max, ms)
      if (ms < min) {
        min = ms
        fastest = url
      }
    }
    return { fastest, max }
  })

  function progress(url: string) {
    const ms = results.value.get(url)
    return typeof ms === 'number' ? Math.max(6, Math.round(ms / ranking.value.max * 100)) : 0
  }

  async function measure(url: string) {
    const round = results.value
    const controller = new AbortController()
    controllers.add(controller)
    const timer = window.setTimeout(() => controller.abort(), 8000)
    try {
      const root = url.replace(/\/+$/, '').replace(/\/v1$/, '')
      const start = performance.now()
      const response = await fetch(`${root}/health?t=${Date.now()}`, {
        method: 'GET',
        cache: 'no-store',
        credentials: 'omit',
        referrerPolicy: 'no-referrer',
        signal: controller.signal
      })
      if (!response.ok) throw new Error(String(response.status))
      await response.arrayBuffer()
      round.set(url, Math.max(1, Math.round(performance.now() - start)))
    } catch {
      round.set(url, 'failed')
    } finally {
      window.clearTimeout(timer)
      controllers.delete(controller)
    }
  }

  async function runTest() {
    if (testing.value || !urls.value.length) return
    results.value = new Map()
    testing.value = true
    try {
      await Promise.all([...new Set(urls.value)].map(measure))
    } finally {
      testing.value = false
    }
  }

  function cancel() {
    controllers.forEach(controller => controller.abort())
  }
  watch(urls, (next, previous) => {
    if (next.length === previous.length && next.every((url, i) => url === previous[i])) return
    cancel()
    results.value = new Map()
  })
  onBeforeUnmount(cancel)

  return { results, testing, ranking, progress, runTest }
}
