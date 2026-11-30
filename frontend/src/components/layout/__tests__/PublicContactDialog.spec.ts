import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { nextTick } from 'vue'
import { createI18n } from 'vue-i18n'
import PublicContactDialog from '../PublicContactDialog.vue'
import zh from '@/i18n/locales/zh'

function render(contactInfo = '') {
  return mount(PublicContactDialog, {
    props: { contactInfo },
    global: { plugins: [createPinia(), createI18n({ legacy: false, locale: 'zh', messages: { zh } })] }
  })
}

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  vi.useRealTimers()
})

describe('public contact details', () => {
  it('shows one copy button per contact and copies each value separately', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    vi.stubGlobal('isSecureContext', true)
    const wrapper = render('QQ 交流群：678277929\n客服QQ：3755821761')

    expect(wrapper.findAll('.contact-row')).toHaveLength(2)
    expect(wrapper.findAll('.contact-copy').map(node => node.text())).toEqual(['复制群号', '复制客服 QQ'])
    expect(wrapper.findAll('.contact-label').map(node => node.text())).toEqual(['QQ 交流群', '客服QQ'])
    expect(wrapper.findAll('.contact-value').map(node => node.text())).toEqual(['678277929', '3755821761'])
    expect(wrapper.text()).not.toContain('很高兴')
    expect(wrapper.text()).not.toContain('迅奇')
    expect(wrapper.text()).not.toContain('期待收到')

    await wrapper.findAll('.contact-copy')[0].trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenLastCalledWith('678277929')
    expect(wrapper.findAll('.contact-copy')[0].text()).toBe('已复制')

    await wrapper.findAll('.contact-copy')[1].trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenLastCalledWith('3755821761')
    expect(wrapper.findAll('.contact-copy')[1].text()).toBe('已复制')
    wrapper.unmount()
  })

  it('keeps a single configured contact copyable and updates on settings change', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    vi.stubGlobal('isSecureContext', true)
    const wrapper = render('客服QQ：3755821761')
    expect(wrapper.findAll('.contact-row')).toHaveLength(1)
    await wrapper.get('.contact-copy').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith('3755821761')

    await wrapper.setProps({ contactInfo: 'QQ 交流群：678277929' })
    expect(wrapper.get('.contact-value').text()).toBe('678277929')
    expect(wrapper.get('.contact-copy').text()).toBe('复制群号')
    wrapper.unmount()
  })

  it('preserves free-form legacy contact text and safe HTTP links', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    vi.stubGlobal('isSecureContext', true)
    const legacyContact = '微信：Bzhuzhi QQ：3755821761（工作时间联系）'
    const wrapper = render(`${legacyContact}\r\nhttps://example.com/contact`)
    expect(wrapper.get('.contact-open').attributes('href')).toBe('https://example.com/contact')
    await wrapper.findAll('.contact-copy')[0].trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith(legacyContact)
    await wrapper.setProps({ contactInfo: 'javascript:alert(1)' })
    expect(wrapper.find('.contact-open').exists()).toBe(false)
    expect(wrapper.get('.contact-value').text()).toBe('javascript:alert(1)')
    wrapper.unmount()
  })

  it('shows an empty state without a copy action', () => {
    const wrapper = render('  ')
    expect(wrapper.get('.contact-empty').text()).toContain('暂未配置')
    expect(wrapper.find('.contact-copy').exists()).toBe(false)
    wrapper.unmount()
  })

  it('resets copy feedback after three seconds and whenever the dialog closes or opens', async () => {
    vi.useFakeTimers()
    vi.stubGlobal('navigator', { clipboard: { writeText: vi.fn().mockResolvedValue(undefined) } })
    vi.stubGlobal('isSecureContext', true)
    const wrapper = render('客服QQ：3755821761')
    const dialog = wrapper.get('dialog').element
    Object.defineProperty(dialog, 'showModal', { value: vi.fn() })
    await wrapper.get('.contact-copy').trigger('click')
    await flushPromises()
    expect(wrapper.get('.contact-copy').classes()).toContain('is-copied')
    await vi.advanceTimersByTimeAsync(3000)
    expect(wrapper.get('.contact-copy').text()).toBe('复制客服 QQ')
    await wrapper.get('.contact-copy').trigger('click')
    await flushPromises()
    await wrapper.get('dialog').trigger('close')
    expect(wrapper.get('.contact-copy').classes()).not.toContain('is-copied')
    wrapper.vm.open()
    await nextTick()
    expect(dialog.showModal).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('shows copy failure on the matching button', async () => {
    vi.stubGlobal('navigator', { clipboard: { writeText: vi.fn().mockRejectedValue(new Error('denied')) } })
    vi.stubGlobal('isSecureContext', true)
    Object.defineProperty(document, 'execCommand', { configurable: true, value: vi.fn(() => false) })
    const wrapper = render('QQ 交流群：678277929\n客服QQ：3755821761')
    await wrapper.findAll('.contact-copy')[1].trigger('click')
    await flushPromises()
    expect(wrapper.findAll('.contact-copy')[1].text()).toBe('复制失败')
    expect(wrapper.findAll('.contact-copy')[1].classes()).toContain('is-error')
    expect(wrapper.findAll('.contact-copy')[0].text()).toBe('复制群号')
    wrapper.unmount()
    Reflect.deleteProperty(document, 'execCommand')
  })

  it('prevents duplicate copies and ignores results completed after closing', async () => {
    let finishCopy!: () => void
    const writeText = vi.fn(() => new Promise<void>(resolve => { finishCopy = resolve }))
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    vi.stubGlobal('isSecureContext', true)
    const wrapper = render('QQ 交流群：678277929\n客服QQ：3755821761')
    const buttons = wrapper.findAll('.contact-copy')
    await buttons[0].trigger('click')
    expect(buttons[0].attributes('disabled')).toBeDefined()
    expect(buttons[1].attributes('disabled')).toBeDefined()
    await buttons[0].trigger('click')
    expect(writeText).toHaveBeenCalledOnce()
    await wrapper.get('dialog').trigger('close')
    finishCopy()
    await flushPromises()
    expect(wrapper.findAll('.contact-copy')[0].classes()).not.toContain('is-copied')
    wrapper.unmount()
  })
})
