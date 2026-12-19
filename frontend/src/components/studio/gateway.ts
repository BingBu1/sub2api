import { asDataURL, safeImage, safeRemote, type Turn } from './storage'

export async function gateway(path: string, key: string, signal: AbortSignal, body?: FormData | object, submission?: string) {
  const headers = new Headers({ Authorization: `Bearer ${key}` })
  if (submission) headers.set('X-Studio-Submission', submission)
  let payload: BodyInit | undefined
  if (body instanceof FormData) payload = body
  else if (body) {
    headers.set('Content-Type', 'application/json')
    payload = JSON.stringify(body)
  }
  const response = await fetch(path, {
    method: body ? 'POST' : 'GET',
    body: payload,
    headers,
    signal,
    redirect: 'error',
    credentials: 'omit'
  })
  if (!response.ok) {
    const body = await response.text()
    if (response.status === 404 && path.endsWith('/async') &&
      (body.includes('async image tasks are not enabled') || body.includes('Images API is not supported for this platform'))) {
      throw new AsyncUnavailable(body.slice(0, 350))
    }
    let detail
    try { detail = JSON.parse(body) } catch { /* Non-JSON gateway error */ }
    throw Object.assign(
      new Error(String(detail?.error?.message || detail?.message || `HTTP ${response.status}`).slice(0, 350)),
      { code: detail?.error?.code || detail?.code, status: response.status }
    )
  }
  return response
}
export async function listModels(key: string, signal: AbortSignal, platform?: string): Promise<string[]> {
  if (platform === 'gemini') {
    const result = await (await gateway('/v1beta/models', key, signal)).json()
    return (result.models || []).map((item: { name?: string }) => item.name)
      .filter((name: unknown): name is string => typeof name === 'string')
      .map((name: string) => name.replace(/^models\//, ''))
  }
  const result = await (await gateway('/v1/models', key, signal)).json()
  return (result.data || [])
    .map((item: { id: string }) => item.id)
    .filter((id: unknown) => typeof id === 'string')
}
export interface ImageOptions {
  size?: string
  quality?: string
  count?: number
  platform?: string
  inlineDelivery?: boolean
  imageConfig?: { imageSize?: string; aspectRatio?: string }
}

export const isSeedreamImage = (model: string) => /^(?:doubao-)?seedream-5-0-(?:pro|flash)$/i.test(model.trim())

export const isSeedreamReference = (image: unknown): image is string =>
  safeImage(image) && !/^data:image\/gif;/i.test(image)

function inlineImage(reference: string) {
  const comma = reference.indexOf(',')
  return { mimeType: reference.slice(5, reference.indexOf(';')).toLowerCase(), data: reference.slice(comma + 1) }
}

interface GeminiImagePart {
  inlineData?: { mimeType?: string; data?: string }
  fileData?: { mimeType?: string; fileUri?: string }
  thought?: boolean
}

async function generateGeminiImage(key: string, model: string, prompt: string, references: string[], signal: AbortSignal, options: ImageOptions) {
  const images = await Promise.all(references.map(async reference => {
    if (safeRemote(reference)) {
      // A prior hosted result can belong to a separate CDN. Only the gateway receives the API key.
      const response = await fetch(reference, { signal, credentials: 'omit', referrerPolicy: 'no-referrer', redirect: 'error' })
      if (!response.ok) throw new Error(`Reference image: HTTP ${response.status}`)
      reference = await uploadedImage(await response.blob())
    }
    return { inlineData: inlineImage(reference) }
  }))
  const response = await gateway(`/v1beta/models/${encodeURIComponent(model)}:generateContent`, key, signal, {
    contents: [{ role: 'user', parts: [...images, { text: prompt }] }],
    generationConfig: {
      responseModalities: ['TEXT', 'IMAGE'],
      ...(options.imageConfig ? { imageConfig: options.imageConfig } : {}),
      ...(options.inlineDelivery ? { responseFormat: { image: { delivery: 'inline' } } } : {})
    }
  })
  const payload = await response.json() as {
    candidates?: { content?: { parts?: GeminiImagePart[] }; finishReason?: string }[]
    promptFeedback?: { blockReason?: string }
  }
  const results = (payload.candidates || []).flatMap(candidate => (candidate.content?.parts || []).flatMap(part => {
    if (part.thought) return []
    const media = part.inlineData
    if (media?.data) {
      const mimeType = media.mimeType || (/^iVBORw0KGgo/.test(media.data) ? 'image/png' : /^\/9j\//.test(media.data) ? 'image/jpeg' : '')
      const image = `data:${mimeType};base64,${media.data}`
      if (safeImage(image)) return [image]
    }
    const file = part.fileData
    // Media2 can omit the MIME type for a signed image URL.
    return safeRemote(file?.fileUri) && (!file.mimeType || file.mimeType.startsWith('image/')) ? [file.fileUri] : []
  }))
  if (!results.length) {
    const reason = payload.promptFeedback?.blockReason || payload.candidates?.[0]?.finishReason
    throw new Error(`Gemini returned no image${reason ? ` (${reason})` : ''}`)
  }
  return results
}

class AsyncUnavailable extends Error {}

export function isGeminiRequest(model: string, platform?: string) {
  return platform === 'gemini' || (!platform && /^gemini-/i.test(model))
}

export async function generateImage(
  key: string,
  model: string,
  prompt: string,
  previous: string | string[] | undefined,
  signal: AbortSignal,
  options: ImageOptions = {}
) {
  const references = typeof previous === 'string' ? [previous] : previous || []
  if (!references.every(safeImage)) throw new Error('Invalid image URL')
  if (isGeminiRequest(model, options.platform)) {
    return generateGeminiImage(key, model, prompt, references, signal, options)
  }
  const response = await requestImage(key, model, prompt, references, signal, options, false)
  return readImageResults(await response.json())
}

async function requestImage(
  key: string, model: string, prompt: string, references: string[], signal: AbortSignal,
  options: ImageOptions, background: boolean
) {
  const parameters = {
    model,
    prompt,
    ...(options.size ? { size: options.size } : {}),
    ...(options.quality ? { quality: options.quality } : {}),
    n: options.count ?? 1
  }
  let response: Response
  if (!references.length) response = await gateway(background ? '/v1/images/generations/async' : '/v1/images/generations', key, signal, parameters)
  else if (references.some(safeRemote) || /grok-imagine/i.test(model)) {
    response = await gateway(background ? '/v1/images/edits/async' : '/v1/images/edits', key, signal, {
      ...parameters,
      images: references.map((image_url) => ({ image_url }))
    })
  } else {
    const form = new FormData()
    for (const [field, value] of Object.entries(parameters)) form.set(field, String(value))
    for (const [index, reference] of references.entries()) {
      const { mimeType, data } = inlineImage(reference)
      const bytes = Uint8Array.from(atob(data), char => char.charCodeAt(0))
      const blob = new Blob([bytes], { type: mimeType })
      form.append(references.length === 1 ? 'image' : 'image[]', blob, `image-${index}.${blob.type.split('/')[1]}`)
    }
    response = await gateway(background ? '/v1/images/edits/async' : '/v1/images/edits', key, signal, form)
  }
  return response
}

export async function submitStudioImage(
  key: string, model: string, prompt: string, previous: string | string[] | undefined, signal: AbortSignal,
  options: ImageOptions = {}
) {
  const references = typeof previous === 'string' ? [previous] : previous || []
  if (!references.every(safeImage)) throw new Error('Invalid image URL')
  const response = await requestImage(key, model, prompt, references, signal, options, true)
  return readTaskID(response)
}

// Only an explicit rejection before acceptance permits a second, synchronous request.
export async function runBatchImage(
  session: { unavailable: boolean }, ...args: Parameters<typeof generateImage>
) {
  if (!session.unavailable && !isGeminiRequest(args[1], args[5]?.platform)) {
    try {
      return { status: 'pending' as const, imageTask: await submitStudioImage(...args) }
    } catch (error) {
      if (!(error instanceof AsyncUnavailable)) throw error
      session.unavailable = true
    }
  }
  return { status: 'ready' as const, images: await generateImage(...args) }
}

export async function submitSeedreamImage(
  key: string, model: string, prompt: string, previous: string | string[] | undefined, signal: AbortSignal,
  options: { resolution?: '1K' | '2K'; ratio?: string; count?: number } = {}
) {
  const references = typeof previous === 'string' ? [previous] : previous || []
  if (!references.every(isSeedreamReference)) throw new Error('Seedream supports PNG, JPEG or WebP references')
  const response = await gateway('/v1/images/generations/seedream-task', key, signal, {
    model, prompt, n: options.count ?? 1, response_format: 'url',
    resolution: options.resolution, ratio: options.ratio,
    ...(references.length ? { reference_image_urls: references } : {})
  })
  return readTaskID(response)
}

async function readTaskID(response: Response) {
  if (response.status !== 202) throw new Error('Invalid image task status')
  const { id } = await response.json()
  if (typeof id !== 'string' || !/^imgtask_[a-f0-9]{32}$/.test(id)) throw new Error('Invalid image task ID')
  return id
}

export async function checkImage(key: string, task: string, signal: AbortSignal) {
  const response = await gateway(`/v1/images/tasks/${encodeURIComponent(task)}`, key, signal)
  const result = await response.json()
  if (result.status === 'completed') return { status: 'ready' as const, images: readImageResults(result.result) }
  if (result.status === 'failed') {
    const error = String(result.error?.message || 'Image generation failed').slice(0, 350)
    if (result.error?.type === 'image_save_failed') {
      return { status: 'failed' as const, error, imageSaveFailed: true, refunded: result.refunded === true }
    }
    return { status: 'failed' as const, error }
  }
  return { status: 'pending' as const }
}

function readImageResults(payload: { data?: { b64_json?: string; url?: string }[] }) {
  const results = payload?.data
  const images = (results || []).flatMap((result) => {
    if (result.b64_json) {
      const mime = result.b64_json.startsWith('/9j/') ? 'jpeg' : result.b64_json.startsWith('UklGR') ? 'webp' : 'png'
      const image = `data:image/${mime};base64,${result.b64_json}`
      if (safeImage(image)) return [image]
    }
    return safeImage(result.url) ? [result.url] : []
  })
  if (!images.length) throw new Error('No supported image in response')
  return images
}

export const isSeedance = (model: string) => /seedance/i.test(model)
export const isGrokVideo = (model: string) => /grok[-_ ]imagine[-_ ]video/i.test(model)

function videoBase(model: string) {
  return isSeedance(model) ? '/api/v3/contents/generations/tasks' : '/v1/videos/generations'
}

export interface VideoOptions {
  duration?: number
  resolution?: string
  ratio?: string
  firstFrame?: string
  referenceVideo?: string
  referenceSeconds?: number
}

export async function submitVideo(
  key: string, model: string, prompt: string, signal: AbortSignal, options: VideoOptions = {}, submission?: string
) {
  if (options.firstFrame && !safeImage(options.firstFrame)) throw new Error('Invalid image URL')
  if (options.referenceVideo && !safeRemote(options.referenceVideo)) throw new Error('Invalid video URL')
  const content: object[] = [{ type: 'text', text: prompt }]
  if (options.firstFrame) {
    content.push({ type: 'image_url', image_url: { url: options.firstFrame }, role: 'first_frame' })
  }
  if (options.referenceVideo) {
    content.push({ type: 'video_url', video_url: { url: options.referenceVideo }, role: 'reference_video' })
  }
  const body = isSeedance(model)
    ? {
        model, content, duration: options.duration ?? 5, resolution: options.resolution ?? '720p',
        ...(options.ratio ? { ratio: options.ratio } : {}),
        ...(options.referenceVideo && /-discount$/i.test(model) ? { reference_video_seconds: options.referenceSeconds } : {})
      }
    : isGrokVideo(model)
      ? {
          model, prompt, duration: options.duration, resolution: options.resolution, aspect_ratio: options.ratio,
          ...(options.firstFrame ? { image: { url: options.firstFrame } } : {})
        }
      : { model, prompt }
  const result = await (await gateway(videoBase(model), key, signal, body, isSeedance(model) ? submission : undefined)).json()
  const id =
    result.request_id ||
    result.id ||
    result.task_id ||
    result.data?.request_id ||
    result.data?.id ||
    result.data?.task_id
  if (typeof id !== 'string' || !id.trim() || id === '.' || id === '..')
    throw new Error('No valid video task ID')
  return id
}
function taskPath(turn: Turn) {
  return `${videoBase(turn.model)}/${encodeURIComponent(turn.task!)}`
}
export async function checkVideo(key: string, turn: Turn, signal: AbortSignal) {
  const result = await (await gateway(taskPath(turn), key, signal)).json()
  const status = String(result.status || result.data?.status || '').toLowerCase()
  if (turn.task?.startsWith('studio-')) {
    if (status === 'accepted' && typeof result.provider_task === 'string' && /^[a-zA-Z0-9_.:-]+$/.test(result.provider_task) && !['.', '..'].includes(result.provider_task)) {
      return { status: 'pending' as const, task: result.provider_task, submissionState: undefined }
    }
    if (status === 'failed') return { status: 'failed' as const, submissionState: undefined, released: true }
    return { status: 'pending' as const, submissionState: status === 'submitting' ? 'submitting' as const : 'unconfirmed' as const }
  }
  const url = result.content?.video_url || result.video?.url || result.video_url
  if (['succeeded', 'completed', 'done', 'success'].includes(status))
    return { status: 'ready' as const, remoteVideo: safeRemote(url) ? url : undefined }
  if (['failed', 'cancelled', 'canceled', 'expired', 'error'].includes(status))
    return { status: 'failed' as const, error: String(result.error?.message || status) }
  return { status: 'pending' as const }
}
export async function loadVideo(key: string, turn: Turn, signal: AbortSignal) {
  let response: Response
  if (safeRemote(turn.remoteVideo)) {
    // A provider's signed URL never receives a Zipkiwi credential.
    response = await fetch(turn.remoteVideo, { credentials: 'omit', referrerPolicy: 'no-referrer', signal })
    if (!response.ok) throw new Error('HTTP ' + response.status)
  } else response = await gateway(taskPath(turn) + '/content', key, signal)
  const blob = await response.blob()
  if (!blob.size || (!blob.type.startsWith('video/') && blob.type !== 'application/octet-stream'))
    throw new Error('Invalid video content')
  return {
    url: URL.createObjectURL(blob.type.startsWith('video/') ? blob : blob.slice(0, blob.size, 'video/mp4')),
    extension: blob.type.includes('webm') ? 'webm' : blob.type.includes('quicktime') ? 'mov' : 'mp4'
  }
}
// Allow room for base64 encoding inside a 2 MiB JSON upload. Never alter the source file.
export async function videoReference(file: Blob): Promise<string> {
  const limit = 1500 * 1024
  if (file.size <= limit) return uploadedImage(file)
  if (file.size > 12 * 1024 * 1024 || !/^image\/(png|jpeg|webp|gif)$/.test(file.type)) throw new Error('imageFile')
  const img = new Image()
  const url = URL.createObjectURL(file)
  try {
    img.src = url
    await img.decode()
    const canvas = document.createElement('canvas')
    const ctx = canvas.getContext('2d')
    if (!ctx || !img.naturalWidth || !img.naturalHeight) throw new Error('imageFile')
    for (const edge of [2560, 1920, 1536, 1280]) {
      const scale = Math.min(1, edge / Math.max(img.naturalWidth, img.naturalHeight))
      canvas.width = Math.max(1, Math.round(img.naturalWidth * scale))
      canvas.height = Math.max(1, Math.round(img.naturalHeight * scale))
      ctx.fillStyle = '#fff'
      ctx.fillRect(0, 0, canvas.width, canvas.height)
      ctx.drawImage(img, 0, 0, canvas.width, canvas.height)
      for (const quality of [0.92, 0.82, 0.72]) {
        const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/jpeg', quality))
        if (blob && blob.size <= limit) return asDataURL(blob)
      }
    }
    throw new Error('imageFile')
  } finally { URL.revokeObjectURL(url) }
}

export async function uploadedImage(file: Blob) {
  if (file.size > 12 * 1024 * 1024 || !/^image\/(png|jpeg|webp|gif)$/.test(file.type))
    throw new Error('imageFile')
  return asDataURL(file)
}
