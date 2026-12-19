import { trimChatPhotos, type ChatPhotos } from './chatImages'

export type Mode = 'image' | 'video'
export interface Turn {
  id: string
  thread: string
  prompt: string
  model: string
  keyId: number
  status: 'sending' | 'pending' | 'ready' | 'failed'
  image?: string
  images?: string[]
  task?: string
  submissionState?: 'submitting' | 'unconfirmed'
  released?: boolean
  references?: string[]
  imageTask?: string
  refunded?: boolean
  imageSaveFailed?: boolean
  batch?: string
  batchIndex?: number
  batchState?: 'queued' | 'submitted' | 'generating'
  remoteVideo?: string
  error?: string
}
export interface Card {
  id: string
  x: number
  y: number
  text: string
  image?: string
  videoThread?: string
}
export interface Board {
  id: string
  name: string
  x: number
  y: number
  scale: number
  cards: Card[]
  connections?: { from: string; to: string }[]
}

// One record per board or turn. A new result does not rewrite earlier media.
interface StoredItem<T> {
  owner: number
  collection: string
  id: string
  created: number
  value: T
}
let database: Promise<IDBDatabase> | undefined
function openStore() {
  if (!database)
    database = new Promise<IDBDatabase>((resolve, reject) => {
      const request = indexedDB.open('zipkiwi-studio-workspace', 1)
      request.onupgradeneeded = () => {
        const store = request.result.createObjectStore('items', { keyPath: ['owner', 'collection', 'id'] })
        store.createIndex('collection', ['owner', 'collection'])
      }
      request.onsuccess = () => resolve(request.result)
      request.onerror = () => {
        database = undefined
        reject(request.error)
      }
    })
  return database
}
export async function readItems<T>(owner: number, collection: string, created?: Map<string, number>): Promise<T[]> {
  const db = await openStore()
  return new Promise((resolve, reject) => {
    const request = db
      .transaction('items')
      .objectStore('items')
      .index('collection')
      .getAll([owner, collection])
    request.onsuccess = () => {
      const records: StoredItem<T>[] = request.result
      if (created) for (const record of records) created.set(record.id, record.created)
      resolve(records.sort((a, b) => a.created - b.created).map((record) => record.value))
    }
    request.onerror = () => reject(request.error)
  })
}
export async function saveItem<T extends { id: string }>(owner: number, collection: string, item: T) {
  const value = JSON.parse(JSON.stringify(item)) as T
  const db = await openStore()
  return new Promise<void>((resolve, reject) => {
    const tx = db.transaction('items', 'readwrite')
    tx.oncomplete = () => resolve()
    tx.onabort = () => reject(tx.error)
    const store = tx.objectStore('items')
    const request = store.get([owner, collection, value.id])
    request.onsuccess = () =>
      store.put({ owner, collection, id: value.id, value, created: request.result?.created ?? Date.now() })
  })
}
export function asDataURL(file: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result))
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(file)
  })
}
export function safeImage(value: unknown): value is string {
  return (
    typeof value === 'string' &&
    (/^data:image\/(png|jpeg|webp|gif);base64,[a-z\d+/=\s]+$/i.test(value) || safeRemote(value))
  )
}
export function safeRemote(value: unknown): value is string {
  if (typeof value !== 'string') return false
  try {
    const u = new URL(value)
    return u.protocol === 'https:' && !u.username && !u.password
  } catch {
    return false
  }
}

export async function removeItems(owner: number, collection: string, ids: string[]) {
  const db = await openStore()
  return new Promise<void>((resolve, reject) => {
    const tx = db.transaction('items', 'readwrite')
    tx.oncomplete = () => resolve()
    tx.onabort = () => reject(tx.error)
    for (const id of ids) {
      tx.objectStore('items').delete([owner, collection, id])
      if (collection === 'text-exchanges') tx.objectStore('items').delete([owner, 'chat-images', id])
    }
  })
}

// Store Blobs via structured clone, not the JSON serializer used for text turns.
// Serialize pruning with insertion so simultaneous tabs share one per-account cap.
export async function saveChatPhotos(owner: number, value: ChatPhotos) {
  const db = await openStore()
  const collection = 'chat-images'
  return new Promise<ChatPhotos[]>((resolve, reject) => {
    const tx = db.transaction('items', 'readwrite')
    const store = tx.objectStore('items')
    let changed: ChatPhotos[] = []
    tx.oncomplete = () => resolve(changed)
    tx.onabort = () => reject(tx.error)
    const request = store.index('collection').getAll([owner, collection])
    request.onsuccess = () => {
      const rows: StoredItem<ChatPhotos>[] = request.result
      rows.sort((a, b) => a.created - b.created)
      changed = trimChatPhotos([...rows.map(row => row.value), value])
      for (const [i, update] of changed.entries()) {
        if (update.photos.length) store.put({ ...rows[i], value: update })
        else store.delete([owner, collection, update.id])
      }
      store.put({ owner, collection, id: value.id, created: Date.now(), value })
    }
  })
}
