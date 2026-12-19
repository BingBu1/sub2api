import { afterEach, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import ChatMarkdown from '../ChatMarkdown.vue'
import TextConversation from '../TextConversation.vue'

vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user: { id: 7 } }) }))
vi.mock('@/api/groups', () => ({ getAvailable: async () => [{ id: 12, status: 'active', platform: 'openai', name: 'VIP' }] }))
vi.mock('@/api/modelPlaza', () => ({ getModelPlaza: async () => ({ groups: [{ id: 12, models: [{ name: 'gpt-6.3-astra' }] }] }) }))
vi.mock('../storage', () => ({ readItems: async () => [] }))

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

it('uses the drawer and model sheet on phones, closes on Escape and back, and only fills suggestions', async () => {
  const match = window.matchMedia('(min-width: 1024px)')
  vi.spyOn(window, 'matchMedia').mockImplementation(q => ({ ...match, matches: false, media: q }))
  const original = Object.getOwnPropertyDescriptor(HTMLDialogElement.prototype, 'showModal')
  Object.defineProperty(HTMLDialogElement.prototype, 'showModal', { configurable: true, value(this: HTMLElement) { this.setAttribute('open', '') } })
  vi.spyOn(history, 'pushState').mockImplementation(() => {})
  const view = mount(TextConversation, { props: { owner: 7 }, global })
  try {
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
  } finally {
    view.unmount()
    if (original) Object.defineProperty(HTMLDialogElement.prototype, 'showModal', original)
    else Reflect.deleteProperty(HTMLDialogElement.prototype, 'showModal')
  }
})
