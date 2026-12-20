import { getAvailable } from '@/api/groups'
import { create, list } from '@/api/keys'
import { getModelPlaza } from '@/api/modelPlaza'
import { getPlatformSpec } from '@/constants/platformCatalog'
import type { ApiKey, Group } from '@/types'

export const studioKeyName = 'Zip Studio（自动创建）'
export type StudioMode = 'chat' | 'image'

export function studioModelMatches(name: string, mode: StudioMode) {
  if (/video|seedance|hailuo|^veo|embedding|rerank|audio|^tts-|whisper/i.test(name)) return false
  const image = /image|imagine|banana|imagen|seedream|绘图|生图/i.test(name)
  return mode === 'image' ? image : !image
}

export type StudioGroup = Group & { catalogModels: string[] }
const defaults = {
  chat: { id: 12, model: 'gpt-6.3-astra' },
  image: { id: 24, model: 'seedream-5-0-pro' }
}
export function initialGroup(groups: StudioGroup[], mode: StudioMode, selected?: number) {
  return groups.find(g => g.id === (selected ?? defaults[mode].id))
}
export function initialModel(group: StudioGroup, mode: StudioMode) {
  const preferred = defaults[mode]
  return group.id === preferred.id && group.catalogModels.includes(preferred.model)
    ? preferred.model : group.catalogModels[0] || ''
}

export async function studioGroups(mode: StudioMode): Promise<StudioGroup[]> {
  // The signed-in catalog includes authorized subscription groups. Binding
  // permission alone does not mean a group still serves models for this mode.
  const [available, plaza] = await Promise.all([getAvailable(), getModelPlaza()])
  const catalog = new Map(plaza.groups.map(group => [group.id, group.models]))
  return available.filter(group => {
    if (group.status !== 'active' || group.claude_code_only) return false
    const models = catalog.get(group.id)
    if (!models?.some(model => studioModelMatches(model.name, mode))) return false
    if (mode === 'image') {
      return group.allow_image_generation && ['openai', 'grok', 'gemini'].includes(group.platform)
    }
    const gateway = getPlatformSpec(group.platform)?.gateway
    return !!gateway && gateway !== 'antigravity'
  }).map(group => ({
    ...group,
    catalogModels: (catalog.get(group.id) || []).map(m => m.name).filter(name => studioModelMatches(name, mode))
  }))
}

// Keep only in-flight work, never a cached key. Re-check on each selection so
// deleting or disabling the key takes effect on the next visit. An existing
// active key for the selected group is usable regardless of its display name;
// the fixed Studio name is only used when we really need to create a key.
const pending = new Map<string, Promise<ApiKey>>()
export function resolveStudioKey(owner: number, group: Group, currentOwner: () => number | undefined) {
  const lock = 'zip-studio:' + owner + ':' + group.id
  const existing = pending.get(lock)
  if (existing) return existing
  const matchesGroup = (key: ApiKey) => key.group_id === group.id || (key.group_ids || []).includes(group.id)
  const matches = (key: ApiKey) => key.user_id === owner && key.status === 'active' &&
    matchesGroup(key) && !!key.key
  const resolve = async (): Promise<ApiKey> => {
    let fallback: ApiKey | undefined
    for (let page = 1; ; page++) {
      if (currentOwner() !== owner) throw new DOMException('Session changed', 'AbortError')
      const data = await list(page, 100, { status: 'active', group_id: group.id })
      const found = data.items.find(matches)
      if (found && !fallback) fallback = found
      const studioKey = data.items.find(key => matches(key) && key.name === studioKeyName)
      // Prefer the marked Studio key when several usable keys exist, but keep
      // scanning pages so a later page cannot cause another key to be created.
      if (studioKey) return studioKey
      if (page >= data.pages || !data.items.length) break
    }
    if (fallback) return fallback
    if (currentOwner() !== owner) throw new DOMException('Session changed', 'AbortError')
    const key = await create(studioKeyName, group.id)
    if (!matches(key)) throw new Error('Created API key is not usable for this group')
    return key
  }
  // In supporting browsers serialize the lookup + creation across tabs too.
  const request = (navigator.locks ? navigator.locks.request(lock, resolve) : resolve())
    .finally(() => pending.delete(lock))
  pending.set(lock, request)
  return request
}
