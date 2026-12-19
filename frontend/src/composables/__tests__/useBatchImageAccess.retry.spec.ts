import { beforeEach, describe, expect, it, vi } from 'vitest'

const getAvailable = vi.hoisted(() => vi.fn())
vi.mock('@/api/groups', () => ({ getAvailable }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isAuthenticated: true, user: { id: 7 } }) }))

beforeEach(() => { vi.resetModules(); getAvailable.mockReset() })

describe('batch image access lookup', () => {
  it('retries a failed lookup when another consumer requests access', async () => {
    getAvailable.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce([
      { platform: 'openai', status: 'active', allow_batch_image_generation: true },
    ])
    const { useBatchImageAccess } = await import('../useBatchImageAccess')
    const access = useBatchImageAccess()
    expect(await access.refreshBatchImageAccess()).toBe(false)
    expect(access.batchImageAccessLoaded.value).toBe(false)
    expect(await useBatchImageAccess().refreshBatchImageAccess()).toBe(true)
    expect(getAvailable).toHaveBeenCalledTimes(2)
    expect(access.canUseBatchImage.value).toBe(true)
  })

  it('ignores keys whose group has been disabled', async () => {
    getAvailable.mockResolvedValue([{ platform: 'gemini', status: 'inactive', allow_batch_image_generation: true }])
    const { useBatchImageAccess, keyAllowsBatchImage } = await import('../useBatchImageAccess')
    expect(await useBatchImageAccess().refreshBatchImageAccess()).toBe(false)
    expect(keyAllowsBatchImage({ status: 'active', group: { platform: 'gemini', allow_batch_image_generation: true, status: 'active' } } as never)).toBe(true)
    expect(keyAllowsBatchImage({ status: 'active', group: { platform: 'gemini', allow_batch_image_generation: true, status: 'inactive' } } as never)).toBe(false)
  })

  it('continues caching a successful lookup with no eligible groups', async () => {
    getAvailable.mockResolvedValue([])
    const { useBatchImageAccess } = await import('../useBatchImageAccess')
    const access = useBatchImageAccess()
    expect(await access.refreshBatchImageAccess()).toBe(false)
    expect(access.batchImageAccessLoaded.value).toBe(true)
    expect(await access.refreshBatchImageAccess()).toBe(false)
    expect(getAvailable).toHaveBeenCalledTimes(1)
  })
})
