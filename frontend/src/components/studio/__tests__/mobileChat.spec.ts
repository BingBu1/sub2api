import { afterEach, expect, it, onTestFinished, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import ChatMarkdown from '../ChatMarkdown.vue'
import TextConversation from '../TextConversation.vue'

vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user: { id: 7 } }) }))
vi.mock('@/api/groups', () => ({ getAvailable: async () => [{ id: 12, status: 'active', platform: 'openai', name: 'VIP' }] }))
vi.mock('@/api/modelPlaza', () => ({ getModelPlaza: async () => ({ groups: [{ id: 12, models: [{ name: 'gpt-6.3-astra' }] }] }) }))
const { readItems, getKeys } = vi.hoisted(() => ({ readItems: vi.fn(async (_owner: number, _collection: string): Promise<unknown[]> => []), getKeys: vi.fn() }))
vi.mock('../storage', () => ({ readItems }))
vi.mock('@/api/keys', () => ({ list: getKeys }))

const global = {
  plugins: [createI18n({ legacy: false, locale: 'zh', missingWarn: false, fallbackWarn: false })],
  stubs: { ConfirmDialog: true, RouterLink: true }
}
afterEach(() => { vi.restoreAllMocks() })

it('renders formatted replies and removes executable markup and unsafe link attributes', () => {
  const text = '**炒饭**\n\n- 蛋\n- 米\n\n```js\nlet x = 1\n```\n\n|a|b|\n|---|---|\n|1|2|\n\n[recipe](https://example.org)\n\n<script>alert(1)</script>\n\n<img src=x onerror="alert(2)"><a href="javascript:alert(3)" onclick="alert(4)">x</a>'
  const view = mount(ChatMarkdown, { props: { text } })
  expect(view.get('strong').text()).toBe('炒饭')
  expect(view.findAll('li')).toHaveLength(2)
  expect(view.get('pre code').text()).toContain('let x')
  expect(view.findAll('tbody td')).toHaveLength(2)
  expect(view.get('a[href]').attributes()).toMatchObject({ target: '_blank', rel: 'noopener noreferrer' })
  expect(view.html()).not.toMatch(/<script|onerror|onclick|javascript:/i)
})

it('renders partial streaming emphasis and incomplete code fences as isolated snapshots', async () => {
  const view = mount(ChatMarkdown, { props: { text: '这是一盘**炒' } })
  expect(view.text()).toContain('炒')
  await view.setProps({ text: '这是一盘**炒饭**\n\n```js\nconst x' })
  expect(view.get('strong').text()).toBe('炒饭')
  expect(view.get('pre').text()).toContain('const x')
})

function mobileView() {
  const match = window.matchMedia('(min-width: 1024px)')
  vi.spyOn(window, 'matchMedia').mockImplementation(q => ({ ...match, matches: false, media: q }))
  const original = Object.getOwnPropertyDescriptor(HTMLDialogElement.prototype, 'showModal')
  Object.defineProperty(HTMLDialogElement.prototype, 'showModal', { configurable: true, value(this: HTMLElement) { this.setAttribute('open', '') } })
  vi.spyOn(history, 'pushState').mockImplementation(() => {})
  const view = mount(TextConversation, { props: { owner: 7 }, global, attachTo: document.body })
  onTestFinished(() => {
    view.unmount()
    if (original) Object.defineProperty(HTMLDialogElement.prototype, 'showModal', original)
    else Reflect.deleteProperty(HTMLDialogElement.prototype, 'showModal')
  })
  return view
}

it('uses the drawer and model sheet on phones, closes on Escape and back, and only fills suggestions', async () => {
  const view = mobileView()
  await flushPromises()
  expect(view.find('select').exists()).toBe(false)
  expect(view.get('.mobile-model').text()).toContain('gpt-6.3-astra')
  await view.get('.mobile-welcome button').trigger('click')
  expect(view.get('textarea').element.value).toBe('studio.suggestPhoto')
  expect(view.find('article').exists()).toBe(false)
  await view.get('.mobile-bar button').trigger('click')
  expect(view.get('dialog.drawer').text()).toContain('studio.device')
  await view.get('dialog.drawer').trigger('keydown', { key: 'Escape' })
  await vi.waitFor(() => expect(view.find('dialog').exists()).toBe(false))
  await view.get('.mobile-model').trigger('click')
  expect(view.findAll('dialog.sheet [aria-pressed="true"]')).toHaveLength(2)
  window.dispatchEvent(new PopStateEvent('popstate'))
  await vi.waitFor(() => expect(view.find('dialog').exists()).toBe(false))
})
function loadHistory(counts: number[]) {
  readItems.mockImplementationOnce(async () => counts.map((imageCount, i) => ({
    id: String(i), thread: 'saved', prompt: 'Previous question', answer: 'Reply', complete: true, imageCount
  })))
}

it('disables both new buttons on an empty thread, then resets and focuses a populated thread', async () => {
  loadHistory([0])
  const view = mobileView()
  await flushPromises()
  const button = view.get('.mobile-new')
  expect(button.attributes('disabled')).toBeDefined()
  expect(button.attributes('aria-disabled')).toBe('true')
  await view.get('.mobile-bar button').trigger('click')
  expect(view.get('.new-thread').attributes('disabled')).toBeDefined()
  await view.get('.thread').trigger('click')
  await vi.waitFor(() => expect(view.find('dialog').exists()).toBe(false))
  expect(button.attributes('disabled')).toBeUndefined()
  await button.trigger('click')
  expect(view.find('.mobile-welcome').exists()).toBe(true)
  expect(view.find('article').exists()).toBe(false)
  expect(document.activeElement).toBe(view.get('textarea').element)
})

it('prevents starting a new chat while a request is in progress', async () => {
  loadHistory([0])
  const view = mobileView()
  await flushPromises()
  await view.get('.mobile-bar button').trigger('click')
  await view.get('.thread').trigger('click')
  await vi.waitFor(() => expect(view.find('dialog').exists()).toBe(false))
  let finish!: () => void
  getKeys.mockReturnValueOnce(new Promise((_, reject) => { finish = () => reject(new Error('cancelled')) }))
  await view.get('textarea').setValue('question')
  await view.get('form').trigger('submit')
  await flushPromises()
  expect(view.get('.mobile-new').attributes('disabled')).toBeDefined()
  await view.get('.mobile-bar button').trigger('click')
  expect(view.get('.new-thread').attributes('aria-disabled')).toBe('true')
  finish()
  await flushPromises()
  expect(view.get('.mobile-new').attributes('disabled')).toBeUndefined()
})

it.each([
  { counts: [0], shown: false },
  { counts: [0, 3, 0], shown: false },
  { counts: [1, 0, 1], shown: true }
])('shows the older-photo hint only when history omits a round: $counts', async ({ counts, shown }) => {
  loadHistory(counts)
  const view = mobileView()
  await flushPromises()
  await view.get('.mobile-bar button').trigger('click')
  await view.get('.thread').trigger('click')
  expect(view.text().includes('studio.chatImageHint')).toBe(shown)
})
