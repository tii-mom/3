import { beforeEach, describe, expect, it, vi } from 'vitest'
import { getSessionCSRFToken, setSessionAccessToken } from '@/api/authSession'
import { useA9WalletAuth } from '../useA9WalletAuth'

const stubs = vi.hoisted(() => ({
  setA9AuthResponse: vi.fn(),
  challenge: vi.fn(),
  bindChallenge: vi.fn(),
  bindVerify: vi.fn(),
  verify: vi.fn(),
  connect: vi.fn(),
}))
vi.mock('@/api/a9', () => ({ a9API: stubs }))
vi.mock('@/api/auth', () => ({
  isTotp2FARequired: (v: { requires_2fa?: boolean }) => v?.requires_2fa === true,
}))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ setA9AuthResponse: stubs.setA9AuthResponse }) }))
vi.mock('../useA9TonConnect', () => ({ connectA9WalletWithProof: stubs.connect }))

describe('A9 wallet login', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    stubs.challenge.mockResolvedValue({ data: { payload: 'local' } })
    stubs.connect.mockResolvedValue({ verifyPayload: {} })
  })
  it('gives the modal a pending challenge without adopting an authenticated session', async () => {
    const pending = { requires_2fa: true, temp_token: 'local-only', user_email_masked: 'local' }
    stubs.verify.mockResolvedValue({ data: pending })
    const { loginWithWallet, busy } = useA9WalletAuth()
    expect(await loginWithWallet()).toEqual(pending)
    expect(stubs.setA9AuthResponse).not.toHaveBeenCalled()
    expect(busy.value).toBe(false)
  })
  it('stops a wallet bind when another tab signs in during the prompt', async () => {
    setSessionAccessToken('local')
    stubs.bindChallenge.mockResolvedValue({ data: { payload: 'local' } })
    stubs.connect.mockImplementation(async () => {
      localStorage.setItem('a9_session_revision', 'another-tab')
      return { verifyPayload: {} }
    })
    await expect(useA9WalletAuth().bindWallet()).rejects.toThrow('登录状态已变化')
    expect(stubs.bindVerify).not.toHaveBeenCalled()
  })

  it('pairs a completed wallet login with the new anti-forgery token', async () => {
    stubs.verify.mockResolvedValue({ data: { access_token: 'local', user: { id: 4 }, csrf_token: 'local-only' } })
    await useA9WalletAuth().loginWithWallet()
    expect(getSessionCSRFToken()).toBe('local-only')
  })

  it('adopts a complete login exactly once', async () => {
    const complete = { access_token: 'local-only', user: { id: 1 } }
    stubs.verify.mockResolvedValue({ data: complete })
    const { loginWithWallet } = useA9WalletAuth()
    await loginWithWallet()
    expect(stubs.setA9AuthResponse).toHaveBeenCalledTimes(1)
    expect(stubs.setA9AuthResponse).toHaveBeenCalledWith(complete)
  })
  it.each([{ requires_2fa: true }, {}, { access_token: 'missing-user' }])(
    'rejects incomplete responses without storing a session', async (data) => {
      stubs.verify.mockResolvedValue({ data })
      const { loginWithWallet } = useA9WalletAuth()
      await expect(loginWithWallet()).rejects.toThrow()
      expect(stubs.setA9AuthResponse).not.toHaveBeenCalled()
    }
  )
  it('does not report success for a second click during connection', async () => {
    const { loginWithWallet } = useA9WalletAuth()
    stubs.verify.mockResolvedValue({ data: { requires_2fa: true, temp_token: 'local' } })
    const first = loginWithWallet()
    await expect(loginWithWallet()).rejects.toThrow()
    await first
    expect(stubs.challenge).toHaveBeenCalledTimes(1)
  })
})
