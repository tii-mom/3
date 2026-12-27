import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import AmountInput from '../AmountInput.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('amount display', () => {
  it('keeps the entered value while showing the currency of the chosen method', async () => {
    const wrapper = mount(AmountInput, { props: { modelValue: 10, currency: 'CNY' } })
    expect(wrapper.text()).toContain('CNY')
    expect(wrapper.text()).toContain('¥')
    expect(wrapper.text()).not.toContain('$')
    await wrapper.setProps({ currency: 'USD' })
    expect(wrapper.text()).toContain('$')
    expect(wrapper.get('input').element.value).toBe('10')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })

  it('does not show a different amount from the accepted two-decimal input', async () => {
    const wrapper = mount(AmountInput, { props: { modelValue: null } })
    await wrapper.get('input').setValue('10.01')
    await wrapper.get('input').setValue('10.019')
    expect(wrapper.get('input').element.value).toBe('10.01')
    expect(wrapper.emitted('update:modelValue')).toEqual([[10.01]])
  })
})
