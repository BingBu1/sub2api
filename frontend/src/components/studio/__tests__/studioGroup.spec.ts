import { beforeEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import type { Group } from '@/types'
import { resolveStudioKey, studioGroups, studioKeyName } from '../studioGroup'
import StudioGroupPicker from '../StudioGroupPicker.vue'
import StudioChat from '../StudioChat.vue'

const { list, create, getAvailable, plaza, listModels } = vi.hoisted(() => ({
  list: vi.fn(), create: vi.fn(), getAvailable: vi.fn(), plaza: vi.fn(), listModels: vi.fn(),
}))
vi.mock('@/api/keys', () => ({ list, create }))
vi.mock('@/api/groups', () => ({ getAvailable }))
vi.mock('@/api/modelPlaza', () => ({ getModelPlaza: plaza }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user: { id: 1 } }) }))
vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }), onBeforeRouteLeave: vi.fn() }))
vi.mock('../storage', () => ({ readItems: async () => [] }))
vi.mock('../gateway', () => ({ listModels, isGrokVideo: () => false, isSeedance: () => false, isSeedreamImage: () => false }))
const group = { id: 7, name: 'Studio', platform: 'openai', status: 'active', allow_image_generation: true } as Group
const key = { id: 91, user_id: 1, key: 'mock', group_id: 7, name: studioKeyName, status: 'active' }
const resolve = () => resolveStudioKey(1, group, () => 1)
const global = {
  plugins: [createI18n({ legacy: false, locale: 'zh', missingWarn: false, fallbackWarn: false })],
  stubs: { RouterLink: { template: '<a><slot /></a>' }, ConfirmDialog: true },
}
beforeEach(() => {
  vi.resetAllMocks()
  getAvailable.mockResolvedValue([group])
  plaza.mockResolvedValue({ groups: [{ id: 7, models: [{ name: 'gpt-image-2' }] }] })
  list.mockResolvedValue({ items: [], pages: 1 })
  create.mockResolvedValue(key)
  listModels.mockResolvedValue(['seedance-2'])
})

it('reuses the first matching active key, even on a later page', async () => {
  list.mockResolvedValueOnce({ items: [{ ...key, name: 'personal' }], pages: 2 })
    .mockResolvedValueOnce({ items: [key, { ...key, id: 92 }], pages: 2 })
  expect(await resolve()).toEqual(key)
  expect(list).toHaveBeenCalledTimes(2)
  expect(create).not.toHaveBeenCalled()
})

it('reuses an existing active key even when it has a custom name', async () => {
  const manual = { ...key, name: '我的 API Key' }
  list.mockResolvedValue({ items: [manual], pages: 1 })
  expect(await resolve()).toEqual(manual)
  expect(create).not.toHaveBeenCalled()
})

it('recognizes a multi-group key when the selected group is secondary', async () => {
  const multi = { ...key, name: '我的多分组 Key', group_id: 3, group_ids: [3, 7] }
  list.mockResolvedValue({ items: [multi], pages: 1 })
  expect(await resolve()).toEqual(multi)
  expect(create).not.toHaveBeenCalled()
})

it('does not list or create keys when changing the selected group', async () => {
  const second = { ...group, id: 8, name: 'Second group' }
  getAvailable.mockResolvedValue([group, second])
  plaza.mockResolvedValue({ groups: [group, second].map(item => ({ id: item.id, models: [{ name: 'gpt-image-2' }] })) })
  const wrapper = mount(StudioGroupPicker, { props: { owner: 1, mode: 'image', disabled: false }, global })
  await flushPromises()
  await wrapper.get('select').setValue('8')
  await flushPromises()
  expect(wrapper.emitted('catalog')?.at(-1)?.[0]).toMatchObject({ id: 8 })
  expect(list).not.toHaveBeenCalled()
  expect(create).not.toHaveBeenCalled()
  wrapper.unmount()
})

it('coalesces concurrent lookups and checks again after deletion', async () => {
  await Promise.all([resolve(), resolve(), resolve()])
  expect(list).toHaveBeenCalledTimes(1)
  expect(create).toHaveBeenCalledTimes(1)
  expect(create).toHaveBeenCalledWith('Zip Studio（自动创建）', 7)
  await resolve()
  expect(create).toHaveBeenCalledTimes(2)
})

it('ignores inactive, other-group and other-owner keys when no usable group key exists', async () => {
  list.mockResolvedValue({ pages: 1, items: [{ ...key, status: 'inactive' },
    { ...key, group_id: 9 }, { ...key, user_id: 2 }] })
  expect(await resolve()).toEqual(key)
  expect(create).toHaveBeenCalledTimes(1)
})

it('uses the user group list and excludes media-only and disabled groups from chat', async () => {
  getAvailable.mockResolvedValue([group, { ...group, id: 8 }, { ...group, id: 9, status: 'inactive' },
    { ...group, id: 10, subscription_type: 'subscription', allow_image_generation: false }])
  plaza.mockResolvedValue({ groups: [{ id: 7, models: [{ name: 'seedream-5-0-pro' }] },
    { id: 8, models: [{ name: 'seedance-2' }] }, { id: 10, models: [{ name: 'gpt-chat' }] }] })
  expect((await studioGroups('chat')).map(g => g.id)).toEqual([10])
  expect((await studioGroups('image')).map(g => g.id)).toEqual([7])
})

it('hides groups that lose all listed models and shows them again when service resumes', async () => {
  getAvailable.mockResolvedValue([group, { ...group, id: 8 }, { ...group, id: 9 }])
  const models = [{ name: 'gpt-image-2' }]
  const groups = [{ id: 8, models: [] as typeof models }, { id: 9, models }, { id: 12, models }]
  plaza.mockResolvedValue({ groups })
  expect((await studioGroups('image')).map(g => g.id)).toEqual([9])
  groups.push({ id: 7, models })
  expect((await studioGroups('image')).map(g => g.id)).toEqual([7, 9])
  expect(create).not.toHaveBeenCalled()
})

it('offers a retry instead of selecting unverified groups on a catalog error', async () => {
  plaza.mockRejectedValueOnce(new Error('catalog unavailable'))
  const wrapper = mount(StudioGroupPicker, { props: { owner: 1, mode: 'image', disabled: false }, global })
  await flushPromises()
  expect(wrapper.get('select').element.disabled).toBe(true)
  expect(wrapper.find('[role=alert] a').exists()).toBe(false)
  await wrapper.get('button').trigger('click')
  await flushPromises()
  expect(wrapper.get('select').text()).toContain('Studio')
  expect(create).not.toHaveBeenCalled()
  wrapper.unmount()
})

it('shows the original creation error and a manual link, then permits retry', async () => {
  create.mockRejectedValueOnce({ message: 'group limit reached' })
  const wrapper = mount(StudioGroupPicker, { props: { owner: 1, mode: 'image', disabled: false }, global })
  await flushPromises()
  expect(create).not.toHaveBeenCalled()
  await wrapper.get('select').setValue('7')
  await flushPromises()
  expect(create).not.toHaveBeenCalled()
  await (wrapper.vm as any).acquire()
  await flushPromises()
  expect(wrapper.get('[role=alert]').text()).toContain('group limit reached')
  expect(wrapper.get('[role=alert] a').attributes('to')).toBe('/keys')
  await wrapper.get('button').trigger('click')
  await flushPromises()
  expect(wrapper.emitted('select')?.at(-1)?.[0]).toMatchObject({ id: 91, group })
  wrapper.unmount()
})

it('keeps the existing key selector in video mode without provisioning', async () => {
  list.mockResolvedValue({ items: [{ ...key, name: 'My video key' }], pages: 1 })
  const wrapper = mount(StudioChat, { props: { owner: 1, mode: 'video' }, global })
  await flushPromises()
  expect(wrapper.findComponent(StudioGroupPicker).exists()).toBe(false)
  expect(wrapper.get('select').text()).toContain('My video key')
  expect(listModels).toHaveBeenCalledTimes(1)
  expect(create).not.toHaveBeenCalled()
  wrapper.unmount()
})
