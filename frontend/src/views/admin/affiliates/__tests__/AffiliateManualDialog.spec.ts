import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import AffiliateManualDialog from '../AffiliateManualDialog.vue'
import AffiliateUserPicker from '../AffiliateUserPicker.vue'
import { saveManualOperation } from '../affiliateManualOperation'

const { applyManualOperation, showError, showSuccess } = vi.hoisted(() => ({ applyManualOperation: vi.fn(), showError: vi.fn(), showSuccess: vi.fn() }))
vi.mock('@/api/admin/affiliates', () => ({ affiliatesAPI: { applyManualOperation } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
const inviter = { id: 1, email: 'inviter@example.test', username: 'Inviter' }
const invitee = { id: 2, email: 'invitee@example.test', username: 'Invitee' }
function dialog(kind: 'bind' | 'rebate' = 'rebate') {
  return mount(AffiliateManualDialog, { props: { show: true, kind }, global: { stubs: {
    BaseDialog: { template: '<div><slot/><slot name="footer"/></div>' },
    AffiliateUserPicker: { props: ['modelValue', 'disabled'], template: '<div/>' },
  } } })
}
async function fill(wrapper: ReturnType<typeof dialog>, same = false) {
  wrapper.findAllComponents(AffiliateUserPicker)[0].vm.$emit('update:modelValue', inviter)
  wrapper.findAllComponents(AffiliateUserPicker)[1].vm.$emit('update:modelValue', same ? inviter : invitee)
  await wrapper.get('#manual-note').setValue('missed rebate')
  if (wrapper.find('#manual-amount').exists()) await wrapper.get('#manual-amount').setValue('12.34567891')
}
describe('manual affiliate mutations', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.setItem('auth_user', JSON.stringify({ id: 7 }))
    saveManualOperation('bind', null); saveManualOperation('rebate', null)
  })
  it('rejects self-invitation and invalid amounts before submission', async () => {
    const wrapper = dialog()
    await fill(wrapper, true)
    expect(wrapper.get('[data-test="manual-submit"]').attributes('disabled')).toBeDefined()
    wrapper.findAllComponents(AffiliateUserPicker)[1].vm.$emit('update:modelValue', invitee)
    for (const value of ['0', '-1', '1000001', '0.000000001']) {
      await wrapper.get('#manual-amount').setValue(value)
      expect(wrapper.get('[data-test="manual-submit"]').attributes('disabled')).toBeDefined()
    }
    expect(applyManualOperation).not.toHaveBeenCalled()
  })
  it('keeps payload and key across unknown outcomes and reopening', async () => {
    applyManualOperation.mockRejectedValueOnce({ status: 504 })
    let wrapper = dialog(); await fill(wrapper)
    await wrapper.get('[data-test="manual-submit"]').trigger('click'); await flushPromises()
    const first = applyManualOperation.mock.calls[0]
    expect(wrapper.get('#manual-amount').attributes('disabled')).toBeDefined()
    wrapper.unmount()
    wrapper = dialog()
    expect(wrapper.get('#manual-note').element).toHaveProperty('value', 'missed rebate')
    applyManualOperation.mockResolvedValueOnce({ replayed: true })
    await wrapper.get('[data-test="manual-submit"]').trigger('click'); await flushPromises()
    expect(applyManualOperation.mock.calls[1]).toEqual(first)
    expect(showSuccess).toHaveBeenCalledWith('admin.affiliates.manual.replayed')
    expect(wrapper.emitted('success')).toHaveLength(1)
  })
  it('unlocks a definitively rejected relationship for correction', async () => {
    applyManualOperation.mockRejectedValueOnce({ status: 409, reason: 'AFFILIATE_ALREADY_BOUND' })
    const wrapper = dialog(); await fill(wrapper)
    await wrapper.get('[data-test="manual-submit"]').trigger('click'); await flushPromises()
    expect(wrapper.get('#manual-amount').attributes('disabled')).toBeUndefined()
    expect(wrapper.emitted('success')).toBeUndefined()
  })
  it('binds without credit and generates a new key only after success', async () => {
    applyManualOperation.mockResolvedValue({ replayed: false })
    const wrapper = dialog('bind'); await fill(wrapper)
    await wrapper.get('[data-test="manual-submit"]').trigger('click'); await flushPromises()
    const first = applyManualOperation.mock.calls[0]
    expect(first[0]).toBe('bind'); expect(first[1].amount).toBe(0)
    await wrapper.setProps({ show: false }); await wrapper.setProps({ show: true }); await fill(wrapper)
    await wrapper.get('[data-test="manual-submit"]').trigger('click'); await flushPromises()
    expect(applyManualOperation.mock.calls[1][2]).not.toBe(first[2])
  })
})
