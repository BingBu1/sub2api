import { gateway } from './gateway'
export interface Exchange {
  id: string
  thread: string
  prompt: string
  answer: string
  model: string
  complete: boolean
}
export function chatMessages(history: Exchange[], prompt: string) {
  const messages = history
    .filter((item) => item.complete)
    .flatMap((item) => [
      { role: 'user', content: item.prompt },
      { role: 'assistant', content: item.answer }
    ])
  return [...messages, { role: 'user', content: prompt }]
}
export async function textReply(
  key: string,
  model: string,
  messages: ReturnType<typeof chatMessages>,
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
