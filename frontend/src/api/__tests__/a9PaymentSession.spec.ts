import { beforeEach, describe, expect, it, vi } from 'vitest'
import { apiClient } from '@/api/client'
import { a9API } from '@/api/a9'
import { capturePaymentSession, clearSessionAuth, setSessionAccessToken } from '@/api/authSession'

vi.mock('@/i18n', () => ({ getLocale: () => 'zh-CN' }))

describe('A9 payment session continuity', () => {
  beforeEach(() => {
    localStorage.clear()
    setSessionAccessToken('current')
  })

  it('does not reissue prepare through the generic 401 refresh/retry path', async () => {
    const adapter = vi.fn(async config => {
      throw { config, response: { status: 401, data: {}, headers: {} } }
    })
    const previous = apiClient.defaults.adapter
    apiClient.defaults.adapter = adapter
    try {
      await expect(a9API.preparePayment(19)).rejects.toMatchObject({ status: 401, code: 'A9_SESSION_CHANGED' })
      expect(adapter).toHaveBeenCalledTimes(1)
    } finally {
      apiClient.defaults.adapter = previous
    }
  })

  it.each(['/shop/orders', '/payment/orders', '/auth/a9/bind/verify', '/auth/a9/verify'])(
    'does not replay %s after a session switch', async url => {
      const adapter = vi.fn(async config => {
        throw { config, response: { status: 401, data: {}, headers: {} } }
      })
      await expect(apiClient.post(url, { payment_type: 'a9' }, { adapter }))
        .rejects.toMatchObject({ status: 401, code: 'A9_SESSION_CHANGED' })
      expect(adapter).toHaveBeenCalledTimes(1)
    })

  it('rejects a concurrent login event even if the same account is used', () => {
    const check = capturePaymentSession()
    expect(check()).toBe(true)
    localStorage.setItem('a9_session_revision', 'another-tab')
    expect(check()).toBe(false)
    expect(capturePaymentSession()()).toBe(false)
  })

  it('rejects a revoked or replaced session', () => {
    const check = capturePaymentSession()
    clearSessionAuth()
    expect(check()).toBe(false)
    setSessionAccessToken('current')
    expect(check()).toBe(false)
    const again = capturePaymentSession()
    setSessionAccessToken('rotated', true)
    expect(again()).toBe(false)
  })

  it('does not put session tokens or wallet details in the shared revision', () => {
    expect(localStorage.getItem('a9_session_revision')).toMatch(/^[\da-f-]{36}$/)
  })
})
