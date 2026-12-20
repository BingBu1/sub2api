import { afterEach, beforeEach, expect, it, onTestFinished, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import StudioChat from '../StudioChat.vue'
import ChatMobileHistory from '../ChatMobileHistory.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import type { Mode, Turn } from '../storage'

const { readItems, removeItems, list, create, generate, listModels } = vi.hoisted(() => ({
  readItems: vi.fn(), removeItems: vi.fn(), list: vi.fn(), create: vi.fn(), generate: vi.fn(), listModels: vi.fn()
}))
vi.mock('@/api/keys', () => ({ list, create }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user: { id: 7 } }) }))
vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }), onBeforeRouteLeave: vi.fn() }))
vi.mock('@/api/groups', () => ({ getAvailable: async () => [24, 25].map(id => ({
  id, name: `Group ${id}`, status: 'active', platform: 'openai', allow_image_generation: true
})) }))
vi.mock('@/api/modelPlaza', () => ({ getModelPlaza: async () => ({ groups: [
  { id: 24, models: [{ name: 'seedream-5-0-pro' }, { name: 'seedream-5-0-flash' }] },
  { id: 25, models: [{ name: 'gpt-image-2' }, { name: 'gemini-3-image' }] }
] }) }))
vi.mock('../storage', async original => ({
  ...await original<typeof import('../storage')>(), readItems, removeItems, saveItem: vi.fn()
}))
vi.mock('../gateway', async original => ({
  ...await original<typeof import('../gateway')>(), listModels, submitSeedreamImage: generate
}))
const turn: Turn = { id: 'a', thread: 'one', prompt: 'Ocean', model: 'seedream-5-0-flash', keyId: 2, status: 'ready' }
const failed: Turn = { ...turn, id: 'b', status: 'failed', error: 'HTTP 502' }
beforeEach(() => {
  vi.resetAllMocks()
  list.mockResolvedValue({ items: [{ id: 2, group_id: 24, name: 'Video', status: 'active', user_id: 7, key: 'mock' }], pages: 1 })
  listModels.mockResolvedValue(['seedance-2-0-discount', 'grok-imagine-video'])
  readItems.mockResolvedValue([])
  vi.spyOn(history, 'pushState').mockImplementation(() => {})
  const old = Object.getOwnPropertyDescriptor(HTMLDialogElement.prototype, 'showModal')
  Object.defineProperty(HTMLDialogElement.prototype, 'showModal', {
    configurable: true, value(this: HTMLElement) { this.setAttribute('open', '') }
  })
  onTestFinished(() => {
    if (old) Object.defineProperty(HTMLDialogElement.prototype, 'showModal', old)
    else Reflect.deleteProperty(HTMLDialogElement.prototype, 'showModal')
  })
})
afterEach(() => { vi.restoreAllMocks() })
async function render(mode: Mode = 'image', batch = false, desktop = false) {
  const match = window.matchMedia('(min-width: 1024px)')
  vi.spyOn(window, 'matchMedia').mockImplementation(q => ({ ...match, matches: desktop, media: q }))
  const view = mount(StudioChat, {
    props: { owner: 7, mode, batch }, attachTo: document.body,
    global: {
      plugins: [createI18n({ legacy: false, locale: 'zh', missingWarn: false, fallbackWarn: false })],
      stubs: { RouterLink: { template: '<a><slot /></a>' }, ConfirmDialog: true }
    }
  })
  onTestFinished(() => view.unmount())
  await flushPromises()
  return view
}

it('disables new on both empty-state entry points and disables empty submission', async () => {
  const view = await render()
  expect(view.get('.mobile-new').attributes('disabled')).toBeDefined()
  expect(view.get('.mobile-send').attributes('disabled')).toBeDefined()
  await view.get('.mobile-bar button').trigger('click')
  expect(view.get('.new-thread').attributes('disabled')).toBeDefined()
  expect(view.find('.thread').exists()).toBe(false)
  expect(view.find('[to="/batch-image"]').exists()).toBe(false)
})
it('starts a new thread at the top and focuses the draft', async () => {
  readItems.mockResolvedValue([turn])
  const view = await render()
  await view.get('textarea').setValue('draft')
  await view.get('.mobile-new').trigger('click')
  await flushPromises()
  expect(view.find('.mobile-welcome').exists()).toBe(true)
  expect(view.get('.mobile-transcript').element.scrollTop).toBe(0)
  expect(document.activeElement).toBe(view.get('textarea').element)
  expect(view.get('textarea').element.value).toBe('')
})
it('opens from the summary, updates the specs and selects groups without acquiring a key', async () => {
  const view = await render()
  await view.get('.mobile-spec').trigger('click')
  await view.get('.sheet-params select').setValue('16:9')
  expect(view.get('.mobile-spec').text()).toContain('16:9 · 2K · ×1')
  await view.findAll('[data-chat-groups] button')[1].trigger('click')
  expect(view.get('.mobile-model').text()).toContain('gpt-image-2')
  await view.get('.sheet-params select').setValue('1536x1024')
  expect(view.get('.mobile-spec').text()).toContain('3:2 · ×1')
  const option = view.findAll('.sheet-options')[1].findAll('button')[1]
  await option.trigger('click')
  expect(option.attributes('aria-pressed')).toBe('true')
  expect(option.find('svg').exists()).toBe(true)
  expect(view.findAll('.sheet-params select')).toHaveLength(2)
  expect(list).not.toHaveBeenCalled()
  expect(create).not.toHaveBeenCalled()
})
it('locks both new buttons during send, then retains the chosen model for another send', async () => {
  let finish!: (id: string) => void
  generate.mockReturnValue(new Promise<string>(resolve => { finish = resolve }))
  const view = await render()
  await view.get('.mobile-model').trigger('click')
  await view.findAll('.sheet-options')[1].findAll('button')[1].trigger('click')
  await view.get('.grab').trigger('click')
  await view.get('textarea').setValue('waves')
  await view.get('textarea').trigger('keydown', { key: 'Enter' })
  await flushPromises()
  expect(generate).toHaveBeenCalledTimes(1)
  expect(view.get('.mobile-new').attributes('disabled')).toBeDefined()
  await view.get('.mobile-bar button').trigger('click')
  expect(view.get('.new-thread').attributes('disabled')).toBeDefined()
  finish('task')
  await flushPromises()
  expect(view.get('.mobile-model').text()).toContain('seedream-5-0-flash')
  await view.get('textarea').setValue('more waves')
  expect(view.get('.mobile-send').attributes('disabled')).toBeUndefined()
  expect(create).not.toHaveBeenCalled()
})
it('shows video controls, hides attachment in video-reference mode and validates discount seconds', async () => {
  const view = await render('video')
  await view.get('textarea').setValue('sunset')
  await view.get('.mobile-model').trigger('click')
  expect(view.findAll('.sheet-params select')).toHaveLength(3)
  expect(view.find('.mobile-row button[type=button]').exists()).toBe(true)
  await view.findAll('.sheet-modes button')[2].trigger('click')
  expect(view.find('.mobile-row button[type=button]').exists()).toBe(false)
  await view.get('[type=url]').setValue('https://example.test/clip.mp4')
  expect(view.get('.mobile-send').attributes('disabled')).toBeDefined()
  await view.get('[type=number]').setValue('3')
  expect(view.get('.mobile-send').attributes('disabled')).toBeUndefined()
  await view.get('.sheet-modes button').trigger('click')
  expect(view.find('[type=url]').exists()).toBe(false)
  expect(view.find('[type=number]').exists()).toBe(false)
})
it.each(['single', 'drawer'])('confirms failed record removal via %s', async via => {
  readItems.mockResolvedValue([turn, failed, { ...failed, id: 'c' }])
  const view = await render()
  if (via === 'single') await view.get('.mobile-failure button').trigger('click')
  else {
    await view.get('.mobile-bar button').trigger('click')
    expect(view.get('.mobile-more button span').text()).toBe('2')
    await view.get('.mobile-more button').trigger('click')
  }
  expect(removeItems).not.toHaveBeenCalled()
  const dialog = view.findAllComponents(ConfirmDialog).find(d => d.props('show'))!
  expect(dialog.props('title')).toBe(via === 'single' ? 'studio.removeFailed' : 'studio.clearFailed')
  dialog.vm.$emit('confirm')
  await flushPromises()
  expect(removeItems).toHaveBeenCalledWith(7, 'image', via === 'single' ? ['b'] : ['b', 'c'])
})
it('dates history by the first turn and deletes only the confirmed thread', async () => {
  readItems.mockImplementation(async (_owner, _mode, created) => {
    created.set('a', 123)
    return [turn, failed, { ...turn, id: 'c', thread: 'two' }]
  })
  const view = await render()
  await view.get('.mobile-bar button').trigger('click')
  const drawer = view.getComponent(ChatMobileHistory)
  expect(drawer.props('items')).toContainEqual({ id: 'one', title: 'Ocean', at: 123 })
  drawer.vm.$emit('remove', 'one')
  await flushPromises()
  expect(removeItems).not.toHaveBeenCalled()
  const dialog = view.findAllComponents(ConfirmDialog).find(d => d.props('show'))!
  expect(dialog.props('title')).toBe('studio.deleteChat')
  dialog.vm.$emit('confirm')
  await flushPromises()
  expect(removeItems).toHaveBeenCalledWith(7, 'image', ['a', 'b'])
  expect(view.findAll('article')).toHaveLength(1)
})
it('leaves batch Enter alone, validates line limits and asks for confirmation before charging', async () => {
  const view = await render('image', true)
  const draft = view.get('textarea')
  await draft.setValue('one\n'.repeat(21))
  expect(view.get('.mobile-send').attributes('disabled')).toBeDefined()
  expect(view.get('[role=alert]').text()).toContain('studio.batchTooMany')
  await draft.setValue('one\ntwo')
  await draft.trigger('keydown', { key: 'Enter' })
  await view.get('form').trigger('submit')
  expect(view.findAllComponents(ConfirmDialog).find(d => d.props('show'))?.props('title')).toBe('studio.batchImage')
  expect(list).not.toHaveBeenCalled()
})
it('preserves both desktop panels without a mobile composer', async () => {
  const view = await render('image', false, true)
  expect(view.find('.studio-settings .studio-form').exists()).toBe(true)
  expect(view.get('.studio-stage .studio-canvas').text()).toContain('studio.previewEmpty')
  expect(view.find('.mobile-bar').exists()).toBe(false)
  expect(view.get('textarea').attributes('rows')).toBe('5')
})
