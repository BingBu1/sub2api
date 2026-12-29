import { onMounted, onUnmounted, ref } from 'vue'

const start = Date.parse('2026-12-28T00:00:00+08:00')
// Includes all of January 3 in Beijing, up to (but excluding) midnight.
const endExclusive = Date.parse('2027-01-04T00:00:00+08:00')

export function useNewYearPromo() {
  const active = ref(false)
  let timer: number | undefined

  function refresh() {
    window.clearTimeout(timer)
    const now = Date.now()
    active.value = now >= start && now < endExclusive
    if (now < endExclusive) {
      const next = now < start ? start : endExclusive
      timer = window.setTimeout(refresh, Math.min(next - now, 2_147_483_647))
    }
  }

  onMounted(() => {
    refresh()
    document.addEventListener('visibilitychange', refresh)
  })
  onUnmounted(() => {
    window.clearTimeout(timer)
    document.removeEventListener('visibilitychange', refresh)
  })
  return active
}
