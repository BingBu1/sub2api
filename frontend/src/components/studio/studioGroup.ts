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

export async function studioGroups(mode: StudioMode): Promise<Group[]> {
  // The plaza can rule out media-only groups, but never grants access. Private
  // subscription groups need not appear in the public model catalog.
  const [available, plaza] = await Promise.all([getAvailable(), getModelPlaza().catch(() => null)])
  const catalog = new Map(plaza?.groups?.map(group => [group.id, group.models]))
  return available.filter(group => {
    if (group.status !== 'active' || group.claude_code_only) return false
    const models = catalog.get(group.id)
    if (models?.length && !models.some(model => studioModelMatches(model.name, mode))) return false
    if (mode === 'image') {
      return group.allow_image_generation && ['openai', 'grok', 'gemini'].includes(group.platform)
    }
    const gateway = getPlatformSpec(group.platform)?.gateway
    if (!gateway || gateway === 'antigravity') return false
    return !!models?.length || !group.allow_image_generation
  })
}

// Keep only in-flight work, never a cached key. Re-check on each selection so
// deleting, renaming or disabling the Studio key takes effect on the next visit.
const pending = new Map<string, Promise<ApiKey>>()
export function resolveStudioKey(owner: number, group: Group, currentOwner: () => number | undefined) {
  const lock = 'zip-studio:' + owner + ':' + group.id
  const existing = pending.get(lock)
  if (existing) return existing
  const matches = (key: ApiKey) => key.user_id === owner && key.status === 'active' &&
    key.group_id === group.id && key.name === studioKeyName && !!key.key
  const resolve = async (): Promise<ApiKey> => {
    for (let page = 1; ; page++) {
      if (currentOwner() !== owner) throw new DOMException('Session changed', 'AbortError')
      const data = await list(page, 100, { status: 'active', group_id: group.id })
      const found = data.items.find(matches)
      if (found) return found
      if (page >= data.pages || !data.items.length) break
    }
    if (currentOwner() !== owner) throw new DOMException('Session changed', 'AbortError')
    const key = await create(studioKeyName, group.id)
    if (!matches(key)) throw new Error()
    return key
  }
  // In supporting browsers serialize the lookup + creation across tabs too.
  const request = (navigator.locks ? navigator.locks.request(lock, resolve) : resolve())
    .finally(() => pending.delete(lock))
  pending.set(lock, request)
  return request
}
