import { asDataURL } from './storage'
import { gateway } from './gateway'
export interface Exchange {
  id: string
  thread: string
  prompt: string
  answer: string
  model: string
  complete: boolean
  imageCount?: number
}
// Only the last completed turn with images supplies photos on the next request.
export function chatImageHistory(history: Exchange[]) {
  let recent: Exchange | undefined
  let hasOlder = false
  for (const item of history) {
    if (!item.complete || !item.imageCount) continue
    if (recent) hasOlder = true
    recent = item
  }
  return { recent, hasOlder }
}
export async function chatMessages(
  history: Exchange[], prompt: string, attachments: Blob[] = [],
  saved = new Map<string, Blob[]>(), allowImages = true
) {
  const turns = history.filter(item => item.complete)
  const recent = allowImages ? chatImageHistory(turns).recent : undefined
  async function userMessage(text: string, photos: Blob[], count: number) {
    const content = [text, ...Array(Math.max(0, count - photos.length)).fill('[图片]')].filter(Boolean).join('\n')
    if (!photos.length) return { role: 'user', content }
    const parts = await Promise.all(photos.map(async photo => ({
      type: 'image_url', image_url: { url: await asDataURL(photo) }
    })))
    return { role: 'user', content: [...(content ? [{ type: 'text', text: content }] : []), ...parts] }
  }
  const messages = []
  for (const item of turns) {
    const photos = item === recent ? saved.get(item.id) || [] : []
    messages.push(await userMessage(item.prompt, photos, item.imageCount || 0))
    messages.push({ role: 'assistant', content: item.answer })
  }
  messages.push(await userMessage(prompt, attachments, attachments.length))
  return messages
}
export async function textReply(
  key: string,
  model: string,
  messages: Awaited<ReturnType<typeof chatMessages>>,
  signal: AbortSignal,
  append: (text: string) => Promise<void>
) {
  const response = await gateway('/v1/chat/completions', key, signal, { model, messages, stream: true })
  if (!response.headers.get('content-type')?.includes('text/event-stream')) {
    const result = await response.json()
    const text = result.choices?.[0]?.message?.content
    if (typeof text === 'string') await append(text)
    return true
  }
  if (!response.body) return false
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader()
  let buffer = '',
    finished = false
  async function frame(event: string) {
    const data = event
      .split(/\r?\n/)
      .filter((line) => line.startsWith('data:'))
      .map((line) => line.slice(5).trimStart())
      .join('\n')
    if (!data) return false
    if (data.trim() === '[DONE]') return true
    const payload = JSON.parse(data)
    if (payload.error) throw new Error(String(payload.error.message || 'Stream error').slice(0, 350))
    const choice = payload.choices?.[0]
    if (typeof choice?.delta?.content === 'string') await append(choice.delta.content)
    if (choice?.finish_reason) finished = true
    return false
  }
  try {
    while (true) {
      const { value, done } = await reader.read()
      buffer += value || ''
      const events = buffer.split(/\r?\n\r?\n/)
      buffer = events.pop() || ''
      for (const event of events) if (await frame(event)) return true
      if (done) return (await frame(buffer)) || finished
    }
  } finally {
    await reader.cancel().catch(() => {})
    reader.releaseLock()
  }
}
