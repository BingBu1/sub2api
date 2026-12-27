import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh/dashboard'
import EndpointPopover from '../EndpointPopover.vue'

const copyToClipboard = vi.fn()
vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({ copyToClipboard })
}))

const base = 'https://default.example.com/'
const backup = { name: '备用线路', endpoint: 'https://backup.example.com/', description: '内测' }
const pending = { name: '待定线路', endpoint: 'https://pending.example.com/', description: '待评估' }

function render(customEndpoints = [backup, pending], apiBaseUrl = base) {
  copyToClipboard.mockResolvedValue(true)
  const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
  return mount(EndpointPopover, {
    props: { apiBaseUrl, customEndpoints },
    global: { plugins: [i18n] }
  })
}

enableAutoUnmount(afterEach)
afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.clearAllMocks()
  vi.unstubAllGlobals()
})

describe('EndpointPopover', () => {
  it('点击触发条可展开，按钮和 Escape 可收起', async () => {
    const wrapper = render()
    const toggle = wrapper.get('[aria-expanded]')
    expect(wrapper.text()).toContain('请求地址 (Base URL)')
    expect(wrapper.find('[role="radiogroup"]').exists()).toBe(false)
    await wrapper.get('.bar-label').trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('[role="radiogroup"]').text()).toContain('内测')
    expect(wrapper.get('[aria-checked="true"]').attributes('value')).toBe('default')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    await toggle.trigger('click')
    await toggle.trigger('keydown', { key: 'Escape' })
    expect(wrapper.find('[role="radiogroup"]').exists()).toBe(false)
  })

  it('在面板内移动焦点保留展开，移出焦点或点击外部收起', async () => {
    const wrapper = render()
    const toggle = wrapper.get('.toggle')
    await toggle.trigger('click')
    await toggle.trigger('focusout', { relatedTarget: wrapper.get('.test').element })
    expect(toggle.attributes('aria-expanded')).toBe('true')
    await wrapper.get('.test').trigger('focusout', { relatedTarget: document.body })
    expect(toggle.attributes('aria-expanded')).toBe('false')
    await toggle.trigger('click')
    document.body.click()
    await flushPromises()
    expect(toggle.attributes('aria-expanded')).toBe('false')
  })

  it('点击地址复制，成功反馈 1.3 秒且不展开', async () => {
    vi.useFakeTimers()
    const wrapper = render([], base.slice(0, -1))
    await wrapper.get('code').trigger('click')
    await vi.advanceTimersByTimeAsync(0)
    expect(copyToClipboard).toHaveBeenCalledWith(base, '已复制')
    expect(wrapper.get('.bar-copy').attributes('aria-label')).toBe('已复制到剪贴板')
    expect(wrapper.get('[aria-expanded]').attributes('aria-expanded')).toBe('false')
    await vi.advanceTimersByTimeAsync(1299)
    expect(wrapper.find('.done').exists()).toBe(true)
    await vi.advanceTimersByTimeAsync(1)
    expect(wrapper.find('.done').exists()).toBe(false)
  })

  it('选择后同步显示名称和地址，根地址与 /v1 同时作用于整列和两种复制按钮', async () => {
    const wrapper = render()
    await wrapper.get('.toggle').trigger('click')
    await wrapper.findAll('input')[1].setValue()
    expect(wrapper.get('.bar-tag').text()).toBe(backup.name)
    expect(wrapper.get('.bar-copy').text()).toBe(backup.endpoint)
    const [root, v1] = wrapper.findAll('[aria-pressed]')
    await v1.trigger('click')
    expect(wrapper.findAll('code').map(el => el.text())).toEqual(
      [backup.endpoint, base, backup.endpoint, pending.endpoint].map(url => url + 'v1')
    )
    await wrapper.get('.row-copy').trigger('click')
    expect(copyToClipboard).toHaveBeenLastCalledWith(base + 'v1', '已复制')
    await wrapper.get('.bar-copy svg').trigger('click')
    expect(copyToClipboard).toHaveBeenLastCalledWith(backup.endpoint + 'v1', '已复制')
    await root.trigger('click')
    expect(wrapper.get('.bar-copy').text()).toBe(backup.endpoint)
  })

  it('无默认入口时跳过禁用项，已含 /v1 的地址不会重复追加', async () => {
    const wrapper = render([pending, { ...backup, endpoint: backup.endpoint + 'v1' }], '')
    await wrapper.get('.toggle').trigger('click')
    await wrapper.findAll('[aria-pressed]')[1].trigger('click')
    expect(wrapper.get('.bar-copy').text()).toBe(backup.endpoint + 'v1')
    await wrapper.setProps({ customEndpoints: [pending, { ...backup, endpoint: '' }] })
    expect(wrapper.find('.bar-copy').exists()).toBe(false)
    expect(wrapper.get('.test').attributes('disabled')).toBeDefined()
  })

  it('待评估、未启用和空地址不能切换、复制或测速', async () => {
    const fetch = vi.fn().mockResolvedValue(new Response('ok'))
    vi.stubGlobal('fetch', fetch)
    const wrapper = render([pending, { ...backup, description: '未启用' }, { ...backup, endpoint: ' ' }])
    await wrapper.get('.toggle').trigger('click')
    const disabled = wrapper.findAll('[aria-disabled="true"]')
    expect(disabled).toHaveLength(3)
    for (const item of disabled) {
      expect(item.attributes('disabled')).toBeDefined()
      await item.trigger('click')
    }
    expect(wrapper.get('.bar-copy').text()).toBe(base)
    expect(wrapper.findAll('.row-copy')).toHaveLength(1)
    await wrapper.get('.test').trigger('click')
    await flushPromises()
    expect(fetch).toHaveBeenCalledTimes(1)
  })

  it('无凭据并发检测到响应体结束，标注最快、进度下限与 HTTP 和跨源失败', async () => {
    let now = 0
    vi.spyOn(performance, 'now').mockImplementation(() => now)
    const response = (ms: number) => ({
      ok: true,
      arrayBuffer: () => new Promise<void>(resolve => {
        queueMicrotask(() => { now = ms; resolve() })
      })
    })
    const fetch = vi.fn()
      .mockResolvedValueOnce(response(300))
      .mockImplementationOnce(async () => {
        await flushPromises()
        return response(10)
      })
      .mockResolvedValueOnce({ ok: false, status: 402 })
      .mockRejectedValueOnce(new TypeError('CORS'))
    vi.stubGlobal('fetch', fetch)
    const wrapper = render([backup, { ...backup, endpoint: 'https://bad.example.com' },
      { ...backup, endpoint: 'https://cors.example.com' }, pending])
    await wrapper.get('.toggle').trigger('click')
    await wrapper.findAll('[aria-pressed]')[1].trigger('click')
    await wrapper.get('.test').trigger('click')
    expect(wrapper.get('.test').text()).toBe('检测中…')
    await wrapper.get('.test').trigger('click')
    await flushPromises()
    await flushPromises()
    expect(fetch).toHaveBeenCalledTimes(4)
    expect(fetch.mock.calls[0][0]).toMatch(/^https:\/\/default\.example\.com\/health\?t=\d+$/)
    expect(fetch.mock.calls[1][0]).toMatch(/^https:\/\/backup\.example\.com\/health\?t=\d+$/)
    for (const [, options] of fetch.mock.calls) {
      expect(options).toMatchObject({ method: 'GET', credentials: 'omit', cache: 'no-store' })
      expect(options.headers).toBeUndefined()
      expect(options.signal).toBeInstanceOf(AbortSignal)
    }
    const rows = wrapper.findAll('.option')
    expect(rows[0].get('.latency').text()).toBe('300ms')
    expect(rows[0].get('.track span').attributes('style')).toContain('100%')
    expect(rows[1].get('.latency').text()).toBe('10ms最快')
    expect(rows[1].get('.track span').attributes('style')).toContain('6%')
    expect(rows[2].text()).toContain('失败')
    expect(rows[3].text()).toContain('失败')
    expect(rows[4].get('.latency').text()).toBe('—')
    expect(wrapper.get('.test').text()).toBe('重新测速')
  })

  it('8 秒超时后允许重新测速，卸载时取消请求', async () => {
    vi.useFakeTimers()
    const fetch = vi.fn((_url, { signal }) => new Promise((_resolve, reject) => {
      signal.addEventListener('abort', () => reject(new Error('aborted')))
    }))
    vi.stubGlobal('fetch', fetch)
    const wrapper = render([])
    await wrapper.get('.toggle').trigger('click')
    await wrapper.get('.test').trigger('click')
    await vi.advanceTimersByTimeAsync(7999)
    expect(fetch.mock.calls[0][1].signal.aborted).toBe(false)
    await vi.advanceTimersByTimeAsync(1)
    expect(wrapper.get('.latency').text()).toBe('失败')
    await wrapper.get('.test').trigger('click')
    wrapper.unmount()
    expect(fetch.mock.calls[1][1].signal.aborted).toBe(true)
  })
})
