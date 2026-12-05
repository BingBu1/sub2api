import { afterEach, describe, expect, it, vi } from 'vitest'
import { generateImage, loadVideo, submitVideo, checkVideo } from '../gateway'
import type { Turn } from '../storage'
const signal = new AbortController().signal
const turn: Turn = {
  id: 'test',
  thread: 't',
  model: 'Seedance2.0-Discount',
  prompt: 'pan left',
  keyId: 2,
  status: 'pending',
  task: 'seedance:123'
}
afterEach(() => vi.unstubAllGlobals())
describe('studio gateway', () => {
  it('passes a prior hosted image via the existing edits contract', async () => {
    const fetch = vi
      .fn()
      .mockResolvedValue(Response.json({ data: [{ url: 'https://assets.example/result.png' }] }))
    vi.stubGlobal('fetch', fetch)
    await generateImage('test-only', 'gpt-image-2', 'new color', 'https://assets.example/input.png', signal)
    expect(fetch.mock.calls[0][0]).toBe('/v1/images/edits')
    expect(JSON.parse(fetch.mock.calls[0][1].body).images).toEqual([
      { image_url: 'https://assets.example/input.png' }
    ])
  })
  it('uses the Seedream generations contract for a hosted reference and preserves the model ID', async () => {
    const fetch = vi.fn().mockResolvedValue(Response.json({ data: [{ url: 'https://assets.example/result.png' }] }))
    vi.stubGlobal('fetch', fetch)
    const url = 'https://assets.example/input.png'
    const id = 'seedream-5-0-pro'
    await generateImage('test-only', id, 'new color', url, signal)
    expect(fetch.mock.calls[0][0]).toBe('/v1/images/generations')
    expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual({
      model: id, prompt: 'new color', n: 1, reference_image_urls: [url]
    })
    await expect(generateImage('test-only', id, 'new color', 'data:image/png;base64,AAAA', signal))
      .rejects.toThrow('Seedream reference images require HTTPS URLs')
    expect(fetch).toHaveBeenCalledTimes(1)
  })
  it('uses the same Seedance task after submission and keeps protected content on the gateway', async () => {
    const fetch = vi
      .fn()
      .mockResolvedValueOnce(Response.json({ id: 'seedance:123' }))
      .mockResolvedValueOnce(
        Response.json({
          status: 'succeeded',
          content: { video_url: '/api/v3/contents/generations/tasks/seedance:123/content' }
        })
      )
    vi.stubGlobal('fetch', fetch)
    expect(await submitVideo('test-only', turn.model, turn.prompt, signal)).toBe(turn.task)
    expect(JSON.parse(fetch.mock.calls[0][1].body)).toMatchObject({ duration: 5, resolution: '720p' })
    expect(await checkVideo('test-only', turn, signal)).toEqual({ status: 'ready', remoteVideo: undefined })
    expect(fetch.mock.calls[1][0]).toBe('/api/v3/contents/generations/tasks/seedance%3A123')
  })
  it('does not attach API credentials to a signed media URL', async () => {
    const fetch = vi.fn().mockResolvedValue(new Response('', { status: 403 }))
    vi.stubGlobal('fetch', fetch)
    await expect(
      loadVideo('test-only', { ...turn, remoteVideo: 'https://cdn.example/file' }, signal)
    ).rejects.toThrow('403')
    expect(fetch.mock.calls[0][1].credentials).toBe('omit')
    expect(fetch.mock.calls[0][1].headers).toBeUndefined()
  })
})
