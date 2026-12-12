import type { AffiliateManualRequest, SimpleUser } from '@/api/admin/affiliates'

export type ManualKind = 'bind' | 'rebate'
export interface ManualOperation {
  key: string
  payload: AffiliateManualRequest
  inviter: SimpleUser
  invitee: SimpleUser
}
const pending = new Map<string, ManualOperation>()
function storageKey(kind: ManualKind): string {
  let adminId: unknown = 'unknown'
  try { adminId = JSON.parse(localStorage.getItem('auth_user') || '{}').id ?? 'unknown' } catch { /* optional storage */ }
  return `sub2api:affiliate-manual:${adminId}:${kind}`
}
export function readManualOperation(kind: ManualKind): ManualOperation | null {
  const key = storageKey(kind)
  if (pending.has(key)) return pending.get(key)!
  try {
    const saved = JSON.parse(sessionStorage.getItem(key) || 'null') as ManualOperation | null
    if (saved?.key && saved.payload && saved.inviter?.id && saved.invitee?.id) {
      pending.set(key, saved)
      return saved
    }
  } catch { /* optional storage */ }
  return null
}
export function saveManualOperation(kind: ManualKind, operation: ManualOperation | null) {
  const key = storageKey(kind)
  if (operation) pending.set(key, operation)
  else pending.delete(key)
  try {
    if (operation) sessionStorage.setItem(key, JSON.stringify(operation))
    else sessionStorage.removeItem(key)
  } catch { /* in-memory retries remain protected */ }
}
