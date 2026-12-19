import { beforeEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { acceptsImages, fitImage, imageSlots, trimChatPhotos } from '../chatImages'
import { initialGroup, initialModel, type StudioGroup, studioKeyName } from '../studioGroup'
import { chatMessages, type Exchange } from '../textReply'
import TextConversation from '../TextConversation.vue'
import StudioChat from '../StudioChat.vue'

const { groups, plaza, list, create, gateway, generate } = vi.hoisted(() => ({
  groups: vi.fn(), plaza: vi.fn(), list: vi.fn(), create: vi.fn(), gateway: vi.fn(), generate: vi.fn()
}))
vi.mock('@/api/groups', () => ({ getAvailable: groups }))
vi.mock('@/api/modelPlaza', () => ({ getModelPlaza: plaza }))
vi.mock('@/api/keys', () => ({ list, create }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user: { id: 1 } }) }))
vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }), onBeforeRouteLeave: vi.fn() }))
vi.mock('../storage', async importOriginal => ({
  ...await importOriginal<typeof import('../storage')>(), readItems: async () => [], saveItem: vi.fn()
}))
vi.mock('../gateway', async importOriginal => ({
  ...await importOriginal<typeof import('../gateway')>(), gateway, submitSeedreamImage: generate
}))
const chat = { id: 12, name: 'renamed', platform: 'openai', status: 'active', catalogModels: ['first', 'gpt-6.3-astra'] } as StudioGroup
const image = { ...chat, id: 24, allow_image_generation: true, catalogModels: ['seedream-4', 'seedream-5-0-pro'] }
const global = {
  plugins: [createI18n({ legacy: false, locale: 'zh', missingWarn: false, fallbackWarn: false })],
  stubs: { RouterLink: { template: '<a><slot /></a>' }, ConfirmDialog: true }
}
beforeEach(() => {
  vi.clearAllMocks()
  groups.mockResolvedValue([chat, image])
  plaza.mockResolvedValue({ groups: [chat, image].map(g => ({ id: g.id, models: g.catalogModels.map(name => ({ name })) })) })
  list.mockResolvedValue({ items: [], pages: 1 })
  create.mockImplementation(async (name, id) => ({ id: 100, group_id: id, user_id: 1, status: 'active', name, key: 'mock' }))
  gateway.mockResolvedValue(new Response(JSON.stringify({ choices: [{ message: { content: 'ok' } }] })))
  generate.mockResolvedValue('test-image')
})

it('keeps a current choice, defaults by ID only, and leaves inaccessible defaults unselected', () => {
  const other = { ...chat, id: 4 }
  expect(initialGroup([chat, other], 'chat', 4)).toBe(other)
  expect(initialGroup([other, chat], 'chat')).toBe(chat)
  expect(initialGroup([other], 'chat')).toBeUndefined()
  expect(initialGroup([], 'image')).toBeUndefined()
  expect(initialModel({ ...chat, catalogModels: ['fallback'] }, 'chat')).toBe('fallback')
})

it('displays the default chat model without a key and provisions only on send', async () => {
  const wrapper = mount(TextConversation, { props: { owner: 1 }, global })
  await flushPromises()
  expect(wrapper.findAll('select').map(s => s.element.value)).toEqual(['12', 'gpt-6.3-astra'])
  expect(list).not.toHaveBeenCalled()
  expect(create).not.toHaveBeenCalled()
  await wrapper.get('textarea').setValue('hello')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(create).toHaveBeenCalledWith(studioKeyName, 12)
  expect(gateway).toHaveBeenCalledTimes(1)
  wrapper.unmount()
})

it('resolves the Seedream key only at generation', async () => {
  const wrapper = mount(StudioChat, { props: { owner: 1, mode: 'image' }, global })
  await flushPromises()
  expect(wrapper.findAll('select').slice(0, 2).map(s => s.element.value)).toEqual(['24', 'seedream-5-0-pro'])
  expect(list).not.toHaveBeenCalled()
  expect(create).not.toHaveBeenCalled()
  await wrapper.get('textarea').setValue('landscape')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  expect(create).toHaveBeenCalledWith(studioKeyName, 24)
  expect(generate).toHaveBeenCalledTimes(1)
  wrapper.unmount()
})

it('does not infer image input from a model name', async () => {
  groups.mockResolvedValue([{ ...chat, platform: 'grok' }])
  const wrapper = mount(TextConversation, { props: { owner: 1 }, global })
  await flushPromises()
  expect(wrapper.get('button[aria-label="studio.attachImages"]').attributes('disabled')).toBeDefined()
  expect(wrapper.text()).toContain('studio.unsupportedImages')
  expect(acceptsImages('unknown')).toBe(false)
  wrapper.unmount()
})

it('resizes in either orientation without upscaling and caps the combined selection at five', () => {
  expect(fitImage(3000, 1500)).toEqual([1568, 784])
  expect(fitImage(1500, 3000)).toEqual([784, 1568])
  expect(fitImage(250, 150)).toEqual([250, 150])
  expect(imageSlots(0, 9)).toBe(5)
  expect(imageSlots(4, 3)).toBe(1)
  expect(imageSlots(5, 1)).toBe(0)
})

it('evicts only the oldest blobs, including part of a turn', () => {
  const a = new Blob(['a']), b = new Blob(['bb']), c = new Blob(['ccc'])
  expect(trimChatPhotos([{ id: '1', photos: [a, b] }, { id: '2', photos: [c] }], 5))
    .toEqual([{ id: '1', photos: [b] }])
})

it('resends only the last complete illustrated history turn, even after a text follow-up', async () => {
  const row: Exchange = { id: 'a', thread: 't', prompt: 'older', answer: 'a', complete: true, model: 'm', imageCount: 1 }
  const past = [row, { ...row, id: 'b', prompt: 'next' }, { ...row, id: 'c', imageCount: 0 }, { ...row, id: 'd', complete: false }]
  const image = new Blob(['jpeg'], { type: 'image/jpeg' })
  const photos = new Map([['a', [image]], ['b', [image]]])
  const messages = await chatMessages(past, 'now', [image], photos)
  expect(messages).toHaveLength(7)
  expect(messages[0].content).toBe('older\n[图片]')
  expect(messages[2].content).toEqual([{ type: 'text', text: 'next' }, { type: 'image_url', image_url: { url: 'data:image/jpeg;base64,anBlZw==' } }])
  expect(messages[6].content).toMatchObject([{ type: 'text', text: 'now' }, { type: 'image_url' }])
  expect(JSON.stringify(await chatMessages(past, 'plain', [], photos, false))).not.toContain('image_url')
  expect((await chatMessages(past, 'plain'))[2].content).toBe('next\n[图片]')
})
