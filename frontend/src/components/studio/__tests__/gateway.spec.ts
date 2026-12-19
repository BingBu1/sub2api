import { afterEach, describe, expect, it, vi } from 'vitest'
import { checkImage, generateImage, loadVideo, submitSeedreamImage, submitVideo, checkVideo } from '../gateway'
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
  it('sends both uploaded references directly as multipart files under the production CSP', async () => {
    const fetch = vi.fn().mockResolvedValue(Response.json({ data: [{ url: 'https://assets.example/result.png' }] }))
    vi.stubGlobal('fetch', fetch)
    await generateImage('test-only', 'gpt-image-2', 'combine', ['data:image/png;base64,AAE=', 'data:image/jpeg;base64,AgME'], signal, { quality: 'medium' })
    expect(fetch).toHaveBeenCalledTimes(1)
    const [path, request] = fetch.mock.calls[0]
    expect(path).toBe('/v1/images/edits')
    expect(request.body.get('quality')).toBe('medium')
    expect(request.body.getAll('image[]').map((file: File) => [file.type, file.size])).toEqual([['image/png', 2], ['image/jpeg', 3]])
  })
  it('sends Gemini native image parts and reads the returned image alongside text', async () => {
    const fetch = vi.fn().mockResolvedValue(Response.json({ candidates: [{ content: { parts: [
      { text: 'Done' }, { inlineData: { mimeType: 'image/webp', data: 'AAE=' } }
    ] } }] }))
    vi.stubGlobal('fetch', fetch)
    const result = await generateImage('test-only', 'gemini-3-pro-image', 'combine', ['data:image/png;base64,AAE=', 'data:image/jpeg;base64,AgME'], signal, { platform: 'gemini' })
    expect(fetch).toHaveBeenCalledTimes(1)
    const [path, request] = fetch.mock.calls[0]
    expect(path).toBe('/v1beta/models/gemini-3-pro-image:generateContent')
    expect(JSON.parse(request.body).contents[0].parts).toEqual([
      { inlineData: { mimeType: 'image/png', data: 'AAE=' } },
      { inlineData: { mimeType: 'image/jpeg', data: 'AgME' } }, { text: 'combine' }
    ])
    expect(result).toEqual(['data:image/webp;base64,AAE='])
  })
  it('returns the signed Gemini image URL when media2 omits the MIME type', async () => {
    const url = 'https://assets.example/output?signature=test'
    const fetch = vi.fn().mockResolvedValue(Response.json({ candidates: [{ finishReason: 'STOP', content: { parts: [
      { fileData: { fileUri: url } }, { fileData: { fileUri: 'https://assets.example/movie', mimeType: 'video/mp4' } },
      { fileData: { fileUri: 'javascript:alert(1)' } }
    ] } }] }))
    vi.stubGlobal('fetch', fetch)
    const imageConfig = { imageSize: '2K', aspectRatio: '1:1' }
    expect(await generateImage('test-only', 'gemini-3.1-flash-image', 'pear', undefined, signal, { imageConfig, inlineDelivery: true })).toEqual([url])
    expect(JSON.parse(fetch.mock.calls[0][1].body).generationConfig).toMatchObject({
      imageConfig, responseFormat: { image: { delivery: 'inline' } }
    })
    expect(fetch).toHaveBeenCalledTimes(1)
  })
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
  it('submits Seedream references once and polls the task for the result', async () => {
    const task = 'imgtask_' + 'a'.repeat(32)
    const image = 'https://assets.example/result.png'
    const fetch = vi.fn()
      .mockResolvedValueOnce(Response.json({ id: task }, { status: 202 }))
      .mockResolvedValueOnce(Response.json({ status: 'processing' }))
      .mockResolvedValueOnce(Response.json({ status: 'completed', result: { data: [{ url: image }] } }))
    vi.stubGlobal('fetch', fetch)
    const references = ['data:image/png;base64,AAAA', 'https://assets.example/input.png']
    expect(await submitSeedreamImage('test-only', 'seedream-5-0-flash', 'new color', references, signal, {
      resolution: '1K', ratio: '16:9', count: 2
    })).toBe(task)
    expect(fetch.mock.calls[0][0]).toBe('/v1/images/generations/seedream-task')
    expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual({
      model: 'seedream-5-0-flash', prompt: 'new color', n: 2, resolution: '1K', ratio: '16:9', response_format: 'url', reference_image_urls: references
    })
    expect(await checkImage('test-only', task, signal)).toEqual({ status: 'pending' })
    expect(await checkImage('test-only', task, signal)).toEqual({ status: 'ready', images: [image] })
    expect(fetch.mock.calls.slice(1).map(([path, options]) => [path, options.method])).toEqual([
      [`/v1/images/tasks/${task}`, 'GET'], [`/v1/images/tasks/${task}`, 'GET']
    ])
    await expect(submitSeedreamImage('test-only', 'seedream-5-0-flash', 'new color', 'data:image/gif;base64,AAAA', signal))
      .rejects.toThrow('Seedream supports PNG, JPEG or WebP references')
    expect(fetch).toHaveBeenCalledTimes(3)
  })
  it('passes an uploaded video first frame using the selected provider contract', async () => {
    const fetch = vi.fn().mockImplementation(() => Response.json({ id: 'fixture-video' }))
    vi.stubGlobal('fetch', fetch)
    const firstFrame = 'data:image/png;base64,AAAA'
    await submitVideo('test-only', turn.model, turn.prompt, signal, { firstFrame })
    await submitVideo('test-only', 'grok-imagine-video', turn.prompt, signal, { firstFrame })
    expect(fetch.mock.calls[0][0]).toBe('/api/v3/contents/generations/tasks')
    expect(JSON.parse(fetch.mock.calls[0][1].body).content).toEqual([
      { type: 'text', text: turn.prompt },
      { type: 'image_url', image_url: { url: firstFrame }, role: 'first_frame' }
    ])
    expect(fetch.mock.calls[1][0]).toBe('/v1/videos/generations')
    expect(JSON.parse(fetch.mock.calls[1][1].body).image).toEqual({ url: firstFrame })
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

it('follows the local ID through uncertain submission without a second create', async () => {
  const id = 'ca40a573-31b6-44aa-ab27-36257afe9da7'
  const task = `studio-${id}`
  const fetch = vi.fn().mockResolvedValueOnce(Response.json({ id: task }, { status: 202 }))
    .mockResolvedValueOnce(Response.json({ status: 'unconfirmed' }))
    .mockResolvedValueOnce(Response.json({ status: 'accepted', provider_task: 'cgt-123' }))
  vi.stubGlobal('fetch', fetch)
  expect(await submitVideo('test-only', turn.model, 'test', signal, {}, id)).toBe(task)
  expect(fetch.mock.calls[0][1].headers.get('X-Studio-Submission')).toBe(id)
  expect(await checkVideo('test-only', { ...turn, task }, signal)).toMatchObject({ status: 'pending', submissionState: 'unconfirmed' })
  expect(await checkVideo('test-only', { ...turn, task }, signal)).toMatchObject({ status: 'pending', task: 'cgt-123' })
  expect(fetch.mock.calls.map(([, options]) => options.method)).toEqual(['POST', 'GET', 'GET'])
})

it.each([true, false, undefined, 'true'])('requires explicit refund confirmation: %s', async refunded => {
  const reply = Response.json({ status: 'failed', refunded, error: { type: 'image_save_failed', message: 'save failed' } })
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(reply))
  try {
    expect(await checkImage('test-only', 'task', new AbortController().signal)).toEqual({
      status: 'failed', error: 'save failed', imageSaveFailed: true, refunded: refunded === true
    })
  } finally { vi.unstubAllGlobals() }
})
