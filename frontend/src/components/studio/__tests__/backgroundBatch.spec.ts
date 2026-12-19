import { afterEach, expect, it, vi } from 'vitest'
import { runBatchImage, submitStudioImage } from '../gateway'

const task = 'imgtask_' + 'a'.repeat(32)
const args = ['test', 'gpt-image-2', 'pear', undefined, new AbortController().signal] as const
const image = 'https://example.org/result.png'
const success = () => Response.json({ data: [{ url: image }] })
afterEach(() => { vi.unstubAllGlobals() })

it('accepts 202 IDs for generation, remote edits and multipart edits', async () => {
  const fetch = vi.fn(async (_path: string, _request: RequestInit) => Response.json({ id: task }, { status: 202 }))
  vi.stubGlobal('fetch', fetch)
  expect(await submitStudioImage(...args)).toBe(task)
  for (const ref of [image, 'data:image/png;base64,AAE=']) {
    expect(await submitStudioImage('test', args[1], args[2], ref, args[4], { count: 2 })).toBe(task)
  }
  expect(fetch.mock.calls.map(([path]) => path)).toEqual(['/v1/images/generations/async', '/v1/images/edits/async', '/v1/images/edits/async'])
  expect(JSON.parse(String(fetch.mock.calls[1][1].body))).toMatchObject({ n: 2, images: [{ image_url: image }] })
  expect((fetch.mock.calls[2][1].body as FormData).get('n')).toBe('2')
})

it.each(['async image tasks are not enabled', 'Images API is not supported for this platform'])(
  'falls back exactly once for 404 %s and skips async on later rows', async message => {
    const fetch = vi.fn().mockResolvedValueOnce(Response.json({ error: { message } }, { status: 404 }))
      .mockImplementation(async () => success())
    vi.stubGlobal('fetch', fetch)
    const session = { unavailable: false }
    expect(await runBatchImage(session, ...args)).toEqual({ status: 'ready', images: [image] })
    expect(fetch).toHaveBeenCalledTimes(2)
    await runBatchImage(session, ...args)
    expect(fetch.mock.calls.map(([url]) => url)).toEqual(['/v1/images/generations/async', '/v1/images/generations', '/v1/images/generations'])
  }
)

it.each([0, 200, 202, 402, 403, 404, 429, 500, 503])('never resubmits after timeout or status %s without explicit denial', async status => {
  const fetch = vi.fn().mockImplementation(async () => {
    if (!status) throw new DOMException('Timeout', 'TimeoutError')
    return Response.json({ id: status === 202 ? 'bad-id' : task, message: status === 404 ? 'model missing' : 'async image tasks are not enabled' }, { status })
  })
  vi.stubGlobal('fetch', fetch)
  const session = { unavailable: false }
  await expect(runBatchImage(session, ...args)).rejects.toThrow()
  expect(fetch).toHaveBeenCalledTimes(1)
  expect(session.unavailable).toBe(false)
})

it('sends Gemini straight to its native synchronous route', async () => {
  const fetch = vi.fn().mockResolvedValue(Response.json({ candidates: [{ content: { parts: [
    { inlineData: { mimeType: 'image/png', data: 'AAE=' } }
  ] } }] }))
  vi.stubGlobal('fetch', fetch)
  const result = await runBatchImage({ unavailable: false }, ...args, { platform: 'gemini' })
  expect(result.status).toBe('ready')
  expect(fetch).toHaveBeenCalledTimes(1)
  expect(fetch.mock.calls[0][0]).toMatch(/^\/v1beta\/models\//)
})
