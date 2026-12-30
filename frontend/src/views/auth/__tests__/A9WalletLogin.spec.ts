import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beginShopLogin } from '@/components/shop/checkoutLogin'
import LoginView from '../LoginView.vue'

const entry = vi.hoisted(() => ({ query: {} as Record<string, string> }))
const stubs = vi.hoisted(() => ({
  push: vi.fn(),
  success: vi.fn(),
  login2FA: vi.fn(),
  loginWithWallet: vi.fn(),
  clearReferral: vi.fn(),
}))
vi.mock('vue-router', () => ({
  useRouter: () => ({ currentRoute: { value: entry }, push: stubs.push }),
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (s: string) => s }) }))
vi.mock('@/api/auth', () => ({
  getPublicSettings: async () => ({ backend_mode_enabled: false }),
  isTotp2FARequired: (v: { requires_2fa?: boolean }) => v?.requires_2fa === true,
  isWeChatWebOAuthEnabled: () => false,
}))
vi.mock('@/stores', () => ({
  useAppStore: () => ({ showSuccess: stubs.success, showError: vi.fn(), showWarning: vi.fn() }),
  useAuthStore: () => ({ login2FA: stubs.login2FA }),
}))
vi.mock('@/composables/useA9WalletAuth', async () => {
  const { ref } = await import('vue')
  return { useA9WalletAuth: () => ({ loginWithWallet: stubs.loginWithWallet, busy: ref(false) }) }
})
vi.mock('@/utils/oauthAffiliate', () => ({ clearAllAffiliateReferralCodes: stubs.clearReferral }))
vi.mock('@/components/layout', () => ({ AuthLayout: { template: '<div><slot /></div>' } }))
vi.mock('@/components/auth/TotpLoginModal.vue', () => ({
  default: {
    props: ['tempToken', 'userEmailMasked'],
    emits: ['verify', 'cancel'],
    methods: { setVerifying() {}, setError() {} },
    template: `<section data-test="pending">
      <button data-test="confirm" @click="$emit('verify', '123456')" />
      <button data-test="cancel" @click="$emit('cancel')" />
    </section>`
  }
}))

describe('A9 login UI and second factor', () => {
  let view: VueWrapper
  beforeEach(async () => {
    vi.clearAllMocks()
    stubs.loginWithWallet.mockResolvedValue({ requires_2fa: true, temp_token: 'local-only' })
    view = mount(LoginView, {
      global: { stubs: { RouterLink: true, Icon: true, LoginAgreementPrompt: true } },
    })
    await flushPromises()
    await view.get('[data-testid="a9-wallet-login-button"]').trigger('click')
    await flushPromises()
    expect(view.find('[data-test="pending"]').exists()).toBe(true)
    expect(stubs.push).not.toHaveBeenCalled()
    expect(stubs.success).not.toHaveBeenCalled()
    expect(stubs.clearReferral).not.toHaveBeenCalled()
  })
  afterEach(() => view?.unmount())

  it('keeps other login channels locked while a challenge is pending', async () => {
    expect(view.get('button[type=submit]').attributes('disabled')).toBeDefined()
    await view.get('[data-testid="a9-wallet-login-button"]').trigger('click')
    expect(stubs.loginWithWallet).toHaveBeenCalledTimes(1)
    await view.get('[data-test="cancel"]').trigger('click')
    expect(view.get('button[type=submit]').attributes('disabled')).toBeUndefined()
  })

  it('cancels without finalizing the login', async () => {
    await view.get('[data-test="cancel"]').trigger('click')
    expect(view.find('[data-test="pending"]').exists()).toBe(false)
    expect(stubs.login2FA).not.toHaveBeenCalled()
    expect(stubs.push).not.toHaveBeenCalled()
  })
  it('keeps the prompt on error and navigates once after verification', async () => {
    stubs.login2FA.mockRejectedValueOnce(new Error('synthetic failure')).mockResolvedValueOnce({})
    await view.get('[data-test="confirm"]').trigger('click')
    await flushPromises()
    expect(stubs.login2FA).toHaveBeenCalledWith('local-only', '123456')
    expect(stubs.push).not.toHaveBeenCalled()
    await view.get('[data-test="confirm"]').trigger('click')
    await flushPromises()
    expect(view.find('[data-test="pending"]').exists()).toBe(false)
    expect(stubs.push).toHaveBeenCalledTimes(1)
    expect(stubs.push).toHaveBeenCalledWith('/dashboard')
    expect(stubs.success).toHaveBeenCalledTimes(1)
  })
})

it('requests a single wallet proof only after the checkout gesture and returns to the same item', async () => {
  const target = '/shop?product=21&method=a9&buy=1'
  const options = { global: { stubs: { RouterLink: true, Icon: true, LoginAgreementPrompt: true } } }
  vi.clearAllMocks()
  entry.query = { redirect: target }
  stubs.loginWithWallet.mockResolvedValue({})
  beginShopLogin(target)
  const first = mount(LoginView, options)
  await flushPromises()
  expect(stubs.loginWithWallet).toHaveBeenCalledTimes(1)
  expect(stubs.push).toHaveBeenCalledWith(target)
  first.unmount()
  const refreshed = mount(LoginView, options)
  await flushPromises()
  expect(stubs.loginWithWallet).toHaveBeenCalledTimes(1)
  refreshed.unmount()
  entry.query = {}
})
