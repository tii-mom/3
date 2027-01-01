import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { usdtLabel, validUsdtRate } from '../usdtReference'
import UsdtReference from '../UsdtReference.vue'
import A9ReferenceSetting from '@/views/admin/shop/A9ReferenceSetting.vue'
import { adminShopAPI } from '@/api/shop'

vi.mock('@/api/shop', () => ({ adminShopAPI: { setA9Reference: vi.fn() } }))
const fetched = (rate: string) => ({ ok: true, json: async () => ({ data: { usdt_per_a9: rate } }) })

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  vi.useRealTimers()
})

describe('A9 merchant reference', () => {
  it('uses the quoted A9 amount with decimal arithmetic, not the fiat price', () => {
    expect(usdtLabel(550000000000, '0.014')).toBe('≈ 7.70 USDT')
    expect(usdtLabel(33340000000, '0.03')).toBe('≈ 1.0002 USDT')
    expect(usdtLabel(9000000000000000, '0.000000000001')).toBe('≈ 0.000009 USDT')
    expect(usdtLabel(1, '0.01')).toBe('< 0.000001 USDT')
    expect(usdtLabel(1000000000, '0.0000015')).toBe('≈ 0.000002 USDT')
    expect(usdtLabel(550000000000, '')).toBe('')
    for (const raw of [undefined, 0, -1, 0.5, NaN, 2 ** 53]) expect(usdtLabel(raw, '1')).toBe('')
    for (const rate of ['0.00', '0', '1e-5', '01', '.23', '-1', '0.0000000000001', '10000000', 1, null]) {
      expect(validUsdtRate(rate)).toBe(false)
    }
  })

  it('refreshes one shared reference and hides it on clear or outage', async () => {
    vi.useFakeTimers()
    const request = vi.fn().mockResolvedValueOnce(fetched('0.014')).mockResolvedValueOnce(fetched(''))
      .mockResolvedValueOnce(fetched('0.1')).mockRejectedValueOnce(new Error('offline'))
    vi.stubGlobal('fetch', request)
    const a = mount(UsdtReference, { props: { raw: 550000000000 } })
    const b = mount(UsdtReference, { props: { raw: 1000000000 } })
    await flushPromises()
    expect(request).toHaveBeenCalledTimes(1)
    expect(request).toHaveBeenCalledWith('/api/v1/public/shop/a9-usdt-reference', expect.objectContaining({ credentials: 'omit', cache: 'no-store' }))
    expect(a.text()).toContain('7.70 USDT')
    expect(b.text()).toContain('0.014 USDT')
    await vi.advanceTimersByTimeAsync(60000)
    expect(a.text()).toBe('')
    await vi.advanceTimersByTimeAsync(60000)
    expect(a.text()).toContain('55.00 USDT')
    await vi.advanceTimersByTimeAsync(60000)
    expect(a.text()).toBe('')
    a.unmount()
    b.unmount()
    await vi.advanceTimersByTimeAsync(60000)
    expect(request).toHaveBeenCalledTimes(4)
  })

  it('can set and explicitly clear the reference without saving payment settings', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(fetched('')))
    const save = vi.mocked(adminShopAPI.setA9Reference)
    save.mockResolvedValueOnce({ data: { usdt_per_a9: '0.014' } } as Awaited<ReturnType<typeof save>>)
    save.mockResolvedValueOnce({ data: { usdt_per_a9: '' } } as Awaited<ReturnType<typeof save>>)
    const form = mount(A9ReferenceSetting)
    await flushPromises()
    expect(form.text()).toContain('当前仅显示 A9')
    expect(form.get('button').text()).toBe('保存参考价')
    await form.get('input').setValue('0')
    await form.trigger('submit')
    expect(save).not.toHaveBeenCalled()
    await form.get('input').setValue('0.014')
    await form.trigger('submit')
    await flushPromises()
    expect(save).toHaveBeenCalledWith('0.014')
    expect(form.text()).toContain('1 A9 = 0.014 USDT')
    await form.get('input').setValue('')
    await form.trigger('submit')
    await flushPromises()
    expect(save).toHaveBeenLastCalledWith('')
    expect(form.emitted('loaded')).toEqual([[''], ['0.014'], ['']])
    form.unmount()
  })

  it('does not overwrite a setting after a failed read', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('offline')))
    const form = mount(A9ReferenceSetting)
    await flushPromises()
    expect(form.get('input').element.disabled).toBe(true)
    expect(form.text()).toContain('重试')
    form.unmount()
  })
})
