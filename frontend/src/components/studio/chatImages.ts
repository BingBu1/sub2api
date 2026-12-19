export const chatImageLimit = 5
export const chatImageBudget = 200 * 1024 * 1024
const maxBytes = 1.5 * 1024 * 1024

// Only enable platforms whose Chat Completions conversion preserves image parts.
export function acceptsImages(platform?: string) {
  return !!platform && ['openai', 'anthropic', 'gemini'].includes(platform)
}
export function imageSlots(used: number, incoming: number) {
  return Math.min(incoming, Math.max(0, chatImageLimit - used))
}
export function fitImage(width: number, height: number, edge = 1568) {
  const scale = Math.min(1, edge / Math.max(width, height))
  return [Math.max(1, Math.round(width * scale)), Math.max(1, Math.round(height * scale))]
}
export async function compressChatImage(file: File) {
  if ((!file.type.startsWith('image/') && !(!file.type && /\.hei[cf]$/i.test(file.name))) || file.type === 'image/svg+xml') {
    throw new Error('Invalid image')
  }
  const url = URL.createObjectURL(file)
  try {
    const img = new Image()
    img.src = url
    await img.decode()
    const canvas = document.createElement('canvas')
    const ctx = canvas.getContext('2d')
    if (!ctx || !img.naturalWidth || !img.naturalHeight) throw new Error('Invalid image')
    for (let edge = 1568; edge >= 256; edge *= 0.8) {
      const [w, h] = fitImage(img.naturalWidth, img.naturalHeight, edge)
      canvas.width = w
      canvas.height = h
      ctx.fillStyle = '#fff'
      ctx.fillRect(0, 0, w, h)
      ctx.drawImage(img, 0, 0, w, h)
      const jpeg = await new Promise<Blob | null>(resolve => canvas.toBlob(resolve, 'image/jpeg', 0.85))
      if (jpeg?.size && jpeg.size <= maxBytes && jpeg.type === 'image/jpeg') return jpeg
    }
    throw new Error('Cannot compress image')
  } finally {
    URL.revokeObjectURL(url)
  }
}

export type ChatPhotos = { id: string; photos: Blob[] }
// Rows arrive in creation order. Return only changed rows, preserving text and
// the original attachment count (stored separately on the exchange).
export function trimChatPhotos(rows: ChatPhotos[], budget = chatImageBudget) {
  let excess = rows.reduce((sum, row) => row.photos.reduce((n, b) => n + b.size, sum), 0) - budget
  const changed: ChatPhotos[] = []
  for (const { id, photos } of rows) {
    if (excess <= 0) break
    let first = 0
    while (first < photos.length && excess > 0) excess -= photos[first++].size
    changed.push({ id, photos: photos.slice(first) })
  }
  return changed
}
