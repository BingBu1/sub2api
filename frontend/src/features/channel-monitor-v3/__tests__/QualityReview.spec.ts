import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import QualityReview from '../QualityReview.vue'

const api = vi.hoisted(() => ({ getQualityReport: vi.fn(), saveQualityRules: vi.fn() }))
vi.mock('@/api/channelMonitorV3', () => api)
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('V3 quality review', () => {
  it('combines account counts, not percentages, and keeps individual findings traceable', async () => {
    const common = { group_id: 1, group_name: 'A', model: 'm', text: 0, mapped: 0, checked: 0, missing: 0, declared: 0, different: 0, unexpected: 0 }
    api.getQualityReport.mockResolvedValue({
      through: '2026-12-19T16:00:00Z', rules: { context_limits: {} },
      items: [
        { ...common, account_id: 1, account_name: 'West', samples: 10, routed: 10, findings: { cost: { at: '2026-12-19T10:00:00Z', value: 12, reference: 9, count: 2 } } },
        { ...common, account_id: 2, account_name: 'East', samples: 30, routed: 0, findings: {} },
      ],
    })
    const page = mount(QualityReview)
    expect(api.getQualityReport).not.toHaveBeenCalled()
    await page.get('button').trigger('click')
    await flushPromises()
    expect(page.text()).toContain('25%')
    expect(page.text()).toContain('West #1')
    expect(page.text()).toContain('12 / 9')
    expect(page.text()).toContain('—')
    await page.get('textarea').setValue('m=invalid')
    await page.get('form').trigger('submit')
    expect(api.saveQualityRules).not.toHaveBeenCalled()
    expect(page.get('[role="alert"]').text()).toContain('invalid')
  })
})
