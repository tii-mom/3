import { beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import { flushPromises, shallowMount } from '@vue/test-utils'
import { a9API } from '@/api/a9'
import { setSessionAccessToken } from '@/api/authSession'
import PaymentView from '../PaymentView.vue'
import { PAYMENT_RECOVERY_STORAGE_KEY } from '@/components/payment/paymentFlow'
import { formatPaymentAmount } from '@/components/payment/currency'
import type { CheckoutInfoResponse, MethodLimit, SubscriptionPlan } from '@/types/payment'

const routeState = vi.hoisted(() => ({
  path: '/purchase',
  query: {} as Record<string, unknown>,
}))

const routerReplace = vi.hoisted(() => vi.fn())
const routerPush = vi.hoisted(() => vi.fn())
const routerResolve = vi.hoisted(() => vi.fn(() => ({ href: '/payment/stripe?mock=1' })))
const createOrder = vi.hoisted(() => vi.fn())
const refreshUser = vi.hoisted(() => vi.fn())
const fetchActiveSubscriptions = vi.hoisted(() => vi.fn().mockResolvedValue(undefined))
const showError = vi.hoisted(() => vi.fn())
const showInfo = vi.hoisted(() => vi.fn())
const showWarning = vi.hoisted(() => vi.fn())
const getCheckoutInfo = vi.hoisted(() => vi.fn())
const bridgeInvoke = vi.hoisted(() => vi.fn())

vi.mock('vue-router', async () => {
  const actual = await vi.importActual<typeof import('vue-router')>('vue-router')
  return {
    ...actual,
    useRoute: () => routeState,
    useRouter: () => ({
      replace: routerReplace,
      push: routerPush,
      resolve: routerResolve,
    }),
  }
})

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  }
})

const authUser = reactive({ id: 31, username: 'demo-user', balance: 0 })
vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    user: authUser,
    refreshUser,
  }),
}))

vi.mock('@/stores/payment', () => ({
  usePaymentStore: () => ({
    createOrder,
  }),
}))

vi.mock('@/stores/subscriptions', () => ({
  useSubscriptionStore: () => ({
    activeSubscriptions: [],
    fetchActiveSubscriptions,
  }),
}))

vi.mock('@/stores', () => ({
  useAppStore: () => ({
    showError,
    showInfo,
    showWarning,
  }),
}))

vi.mock('@/api/payment', () => ({
  paymentAPI: {
    getCheckoutInfo,
  },
}))

vi.mock('@/utils/device', () => ({
  isMobileDevice: () => true,
}))

function checkoutInfoFixture(overrides: Partial<CheckoutInfoResponse> = {}) {
  const wxpayMethod: MethodLimit = {
    daily_limit: 0,
    daily_used: 0,
    daily_remaining: 0,
    single_min: 0,
    single_max: 0,
    fee_rate: 0,
    available: true,
  }
  const data: CheckoutInfoResponse = {
    methods: {
      wxpay: wxpayMethod,
    },
    global_min: 0,
    global_max: 0,
    plans: [],
    balance_disabled: false,
    balance_recharge_multiplier: 1,
    subscription_usd_to_cny_rate: 0,
    recharge_fee_rate: 0,
    help_text: '',
    help_image_url: '',
    stripe_publishable_key: '',
  }

  return {
    data: { ...data, ...overrides },
  }
}

function checkoutInfoWithPlansFixture(options: {
  checkout?: Partial<CheckoutInfoResponse>
  method?: Partial<MethodLimit>
  plan?: Partial<SubscriptionPlan>
} = {}) {
  const base = checkoutInfoFixture(options.checkout).data
  const plan: SubscriptionPlan = {
    id: 7,
    group_id: 3,
    name: 'Starter',
    description: '',
    price: 128,
    original_price: 0,
    validity_days: 30,
    validity_unit: 'day',
    rate_multiplier: 1,
    daily_limit_usd: null,
    weekly_limit_usd: null,
    monthly_limit_usd: null,
    features: [],
    group_platform: 'openai',
    sort_order: 1,
    for_sale: true,
    group_name: 'OpenAI',
    ...options.plan,
  }

  return {
    data: {
      ...base,
      methods: {
        ...base.methods,
        wxpay: {
          ...base.methods.wxpay,
          ...options.method,
        },
      },
      plans: [plan],
    },
  }
}

function jsapiOrderFixture(resumeToken: string) {
  return {
    order_id: 123,
    amount: 88,
    pay_amount: 88,
    fee_rate: 0,
    expires_at: '2099-01-01T00:10:00.000Z',
    payment_type: 'wxpay',
    out_trade_no: 'sub2_jsapi_123',
    result_type: 'jsapi_ready' as const,
    resume_token: resumeToken,
    jsapi: {
      appId: 'wx123',
      timeStamp: '1712345678',
      nonceStr: 'nonce',
      package: 'prepay_id=wx123',
      signType: 'RSA',
      paySign: 'signed',
    },
  }
}

function oauthOrderFixture() {
  return {
    order_id: 456,
    amount: 128,
    pay_amount: 128,
    fee_rate: 0,
    expires_at: '2099-01-01T00:10:00.000Z',
    payment_type: 'wxpay',
    result_type: 'oauth_required' as const,
    oauth: {
      authorize_url: '/api/v1/auth/oauth/wechat/payment/start?payment_type=wxpay&redirect=%2Fpurchase%3Ffrom%3Dwechat',
      appid: 'wx123',
      scope: 'snsapi_base',
      redirect_url: '/auth/wechat/payment/callback',
    },
  }
}

async function mountSubscriptionConfirm(options: Parameters<typeof checkoutInfoWithPlansFixture>[0] = {}) {
  vi.useRealTimers()
  routeState.path = '/purchase'
  routeState.query = {
    tab: 'subscription',
    group: '3',
  }
  routerReplace.mockReset().mockResolvedValue(undefined)
  routerPush.mockReset().mockResolvedValue(undefined)
  routerResolve.mockClear()
  createOrder.mockReset()
  refreshUser.mockReset()
  fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
  showError.mockReset()
  showInfo.mockReset()
  showWarning.mockReset()
  getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoWithPlansFixture(options))
  bridgeInvoke.mockReset()
  window.localStorage.clear()
  ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined

  const wrapper = shallowMount(PaymentView, {
    global: {
      stubs: {
        AppLayout: {
          template: '<div><slot /></div>',
        },
        Teleport: true,
        Transition: false,
      },
    },
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

describe('PaymentView subscription confirmation amounts', () => {
  it('shows the same half-cent rounding on the CNY confirmation and submit button', async () => {
    const wrapper = await mountSubscriptionConfirm({
      checkout: { subscription_usd_to_cny_rate: 7.1 },
      method: { currency: 'CNY' },
      plan: { price: 10.25 },
    })
    const total = formatPaymentAmount(72.78, 'CNY')
    expect(wrapper.text()).toContain(total)
    expect(wrapper.text()).not.toContain(formatPaymentAmount(72.77, 'CNY'))
    expect(wrapper.findAll('button').some(button => button.text().includes(total))).toBe(true)
  })

  it('shows converted CNY pay amount using the subscription rate, not the balance multiplier', async () => {
    const wrapper = await mountSubscriptionConfirm({
      checkout: {
        balance_recharge_multiplier: 0.14,
        subscription_usd_to_cny_rate: 7.15,
      },
      method: {
        currency: 'CNY',
      },
      plan: {
        price: 9.99,
        original_price: 12.99,
      },
    })

    const text = wrapper.text()
    const convertedPrice = formatPaymentAmount(71.43, 'CNY')
    const convertedOriginalPrice = formatPaymentAmount(92.88, 'CNY')

    expect(text).toContain(convertedPrice)
    expect(text).toContain(convertedOriginalPrice)
    expect(text).not.toContain(formatPaymentAmount(9.99, 'CNY'))
    // 换算必须使用订阅汇率（×7.15），而不是余额倍率（÷0.14 = 71.36）
    expect(text).not.toContain(formatPaymentAmount(71.36, 'CNY'))
    expect(wrapper.findAll('button').some(button => button.text().includes(convertedPrice))).toBe(true)
  })

  it('keeps plan price when the subscription rate is not configured or payment currency is not CNY', async () => {
    // opt-in 回归锁：即使余额倍率已配置，未配置订阅汇率时 CNY 订阅仍按 price 直付
    const cnyWrapper = await mountSubscriptionConfirm({
      checkout: {
        balance_recharge_multiplier: 0.14,
        subscription_usd_to_cny_rate: 0,
      },
      method: {
        currency: 'CNY',
      },
      plan: {
        price: 7.99,
      },
    })

    expect(cnyWrapper.text()).toContain(formatPaymentAmount(7.99, 'CNY'))
    expect(cnyWrapper.text()).not.toContain(formatPaymentAmount(57.07, 'CNY'))
    expect(cnyWrapper.text()).not.toContain(formatPaymentAmount(57.13, 'CNY'))

    const usdWrapper = await mountSubscriptionConfirm({
      checkout: {
        subscription_usd_to_cny_rate: 7.15,
      },
      method: {
        currency: 'USD',
      },
      plan: {
        price: 7.99,
        original_price: 9.99,
      },
    })

    expect(usdWrapper.text()).toContain(formatPaymentAmount(7.99, 'USD'))
    expect(usdWrapper.text()).toContain(formatPaymentAmount(9.99, 'USD'))
  })

  it('adds fee rate after CNY rate conversion to match backend pay_amount', async () => {
    const wrapper = await mountSubscriptionConfirm({
      checkout: {
        subscription_usd_to_cny_rate: 7.15,
        recharge_fee_rate: 2.5,
      },
      method: {
        currency: 'CNY',
      },
      plan: {
        price: 9.99,
      },
    })

    const text = wrapper.text()
    const convertedPrice = formatPaymentAmount(71.43, 'CNY')
    const fee = formatPaymentAmount(1.79, 'CNY')
    const total = formatPaymentAmount(73.22, 'CNY')

    expect(text).toContain(convertedPrice)
    expect(text).toContain(fee)
    expect(text).toContain(total)
    expect(wrapper.findAll('button').some(button => button.text().includes(total))).toBe(true)
  })
})

describe('PaymentView payment recovery', () => {
  beforeEach(() => {
    vi.useRealTimers()
    routeState.path = '/purchase'
    routeState.query = {}
    routerReplace.mockReset().mockResolvedValue(undefined)
    routerPush.mockReset().mockResolvedValue(undefined)
    routerResolve.mockClear()
    createOrder.mockReset()
    refreshUser.mockReset()
    fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
    showError.mockReset()
    showInfo.mockReset()
    showWarning.mockReset()
    bridgeInvoke.mockReset()
    window.localStorage.clear()
    ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined
  })

  it('restores a custom EasyPay method as the selected payment method', async () => {
    getCheckoutInfo.mockResolvedValue(checkoutInfoFixture({
      methods: {
        wxpay: checkoutInfoFixture().data.methods.wxpay,
        ldc: {
          daily_limit: 0,
          daily_used: 0,
          daily_remaining: 0,
          single_min: 0,
          single_max: 0,
          fee_rate: 0,
          available: true,
          display_name: 'LDC Pay',
        },
      },
    }))
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, JSON.stringify({
      orderId: 888,
      amount: 66,
      qrCode: 'ldc-qr',
      expiresAt: '2099-01-01T00:10:00.000Z',
      paymentType: 'ldc',
      payUrl: 'https://pay.example.com/ldc',
      outTradeNo: 'sub2_ldc_888',
      clientSecret: '',
      intentId: '',
      currency: '',
      countryCode: '',
      paymentEnv: '',
      payAmount: 66,
      orderType: 'balance',
      paymentMode: 'popup',
      resumeToken: '',
      createdAt: Date.now(),
    }))

    const wrapper = shallowMount(PaymentView, {
      global: {
        stubs: {
          AppLayout: {
            template: '<div><slot /></div>',
          },
          PaymentStatusPanel: {
            template: '<button data-test="payment-done" @click="$emit(\'done\')" />',
          },
          PaymentMethodSelector: {
            props: ['selected'],
            template: '<div data-test="method-selector">{{ selected }}</div>',
          },
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()
    await wrapper.find('[data-test="payment-done"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="method-selector"]').text()).toBe('ldc')
  })
})

describe('PaymentView WeChat JSAPI flow', () => {
  beforeEach(() => {
    routeState.path = '/purchase'
    routeState.query = {
      wechat_resume: '1',
      wechat_resume_token: 'resume-token-123',
    }
    routerReplace.mockReset().mockResolvedValue(undefined)
    routerPush.mockReset().mockResolvedValue(undefined)
    routerResolve.mockClear()
    createOrder.mockReset()
    refreshUser.mockReset()
    fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
    showError.mockReset()
    showInfo.mockReset()
    showWarning.mockReset()
    getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoFixture())
    bridgeInvoke.mockReset()
    window.localStorage.clear()
    ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = {
      invoke: bridgeInvoke,
    }
  })

  it('resets payment state and redirects to /payment/result after JSAPI reports success', async () => {
    createOrder.mockResolvedValue(jsapiOrderFixture('resume-token-123'))
    bridgeInvoke.mockImplementation((_action, _payload, callback) => {
      callback({ err_msg: 'get_brand_wcpay_request:ok' })
    })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(routerReplace).toHaveBeenCalledWith({ path: '/purchase', query: {} })
    expect(routerPush).toHaveBeenCalledWith({
      path: '/payment/result',
      query: {
        order_id: '123',
        out_trade_no: 'sub2_jsapi_123',
        resume_token: 'resume-token-123',
      },
    })
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('resets payment state when JSAPI reports cancellation', async () => {
    createOrder.mockResolvedValue(jsapiOrderFixture('resume-token-cancel'))
    bridgeInvoke.mockImplementation((_action, _payload, callback) => {
      callback({ err_msg: 'get_brand_wcpay_request:cancel' })
    })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(showInfo).toHaveBeenCalledWith('payment.qr.cancelled')
    expect(routerPush).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('clears stale recovery state when JSAPI never becomes available', async () => {
    vi.useFakeTimers()
    createOrder.mockResolvedValue(jsapiOrderFixture('resume-token-missing-bridge'))
    ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined

    const wrapper = shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })

    await flushPromises()
    await vi.advanceTimersByTimeAsync(4000)
    await flushPromises()
    await flushPromises()

    expect(showError).toHaveBeenCalledWith(
      'payment.errors.wechatJsapiUnavailable payment.errors.wechatOpenInWeChatHint',
    )
    expect(routerPush).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
    expect(wrapper.html()).not.toContain('payment-status-panel-stub')
  })

  it('clears a stale recovery snapshot before handling wechat resume callback params', async () => {
    createOrder.mockRejectedValueOnce(new Error('resume failed'))
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, JSON.stringify({
      orderId: 999,
      amount: 66,
      qrCode: 'stale-qr',
      expiresAt: '2099-01-01T00:10:00.000Z',
      paymentType: 'alipay',
      payUrl: 'https://pay.example.com/stale',
      outTradeNo: 'stale-out-trade-no',
      clientSecret: '',
      intentId: '',
      currency: '',
      countryCode: '',
      paymentEnv: '',
      payAmount: 66,
      orderType: 'balance',
      paymentMode: 'popup',
      resumeToken: '',
      createdAt: Date.UTC(2099, 0, 1, 0, 0, 0),
    }))

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({
      wechat_resume_token: 'resume-token-123',
    }))
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('keeps subscription resume context for token-only WeChat callbacks', async () => {
    routeState.query = {
      wechat_resume: '1',
      wechat_resume_token: 'resume-subscription-7',
      payment_type: 'wxpay_direct',
      order_type: 'subscription',
      plan_id: '7',
    }
    getCheckoutInfo.mockResolvedValue(checkoutInfoWithPlansFixture())
    createOrder.mockResolvedValue(oauthOrderFixture())

    const originalLocation = window.location
    const locationState = {
      href: 'http://localhost/purchase',
      origin: 'http://localhost',
    }
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: locationState,
    })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(routerReplace).toHaveBeenCalledWith({ path: '/purchase', query: {} })
    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({
      payment_type: 'wxpay',
      order_type: 'subscription',
      plan_id: 7,
      wechat_resume_token: 'resume-subscription-7',
    }))
    expect(locationState.href).toContain('/api/v1/auth/oauth/wechat/payment/start?')
    expect(new URL(locationState.href, 'http://localhost').searchParams.get('redirect')).toBe(
      '/purchase?from=wechat&payment_type=wxpay&order_type=subscription&plan_id=7',
    )

    Object.defineProperty(window, 'location', {
      configurable: true,
      value: originalLocation,
    })
  })

  it('falls back to QR flow when mobile WeChat payment is unavailable', async () => {
    routeState.query = {
      wechat_resume: '1',
      wechat_resume_token: 'resume-token-h5',
      payment_type: 'wxpay_direct',
    }
    createOrder
      .mockRejectedValueOnce({ reason: 'WECHAT_H5_NOT_AUTHORIZED' })
      .mockResolvedValueOnce({
        order_id: 778,
        amount: 88,
        pay_amount: 88,
        fee_rate: 0,
        expires_at: '2099-01-01T00:10:00.000Z',
        payment_type: 'wxpay',
        qr_code: 'weixin://wxpay/bizpayurl?pr=fallback-native',
        out_trade_no: 'sub2_qr_778',
      })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(createOrder).toHaveBeenNthCalledWith(1, expect.objectContaining({
      payment_type: 'wxpay',
      is_mobile: true,
      wechat_resume_token: 'resume-token-h5',
    }))
    expect(createOrder).toHaveBeenNthCalledWith(2, expect.objectContaining({
      payment_type: 'wxpay',
      is_mobile: false,
      payment_source: 'hosted_redirect',
    }))
    expect(showWarning).toHaveBeenCalledWith('payment.errors.mobilePaymentFallbackToQr')
    expect(showError).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toContain('weixin://wxpay/bizpayurl?pr=fallback-native')
  })
})


describe('A9 checkout visibility', () => {
  const mountCheckout = () => shallowMount(PaymentView, {
    global: { stubs: {
      AppLayout: { template: '<div><slot /></div>' },
      PaymentMethodSelector: {
        props: ['methods', 'selected', 'locked'],
        emits: ['select'],
        template: `<button v-for="m in methods" :key="m.type" :data-channel="m.type" @click="$emit('select', m.type)" />`,
      },
      Teleport: true, Transition: false,
    } },
  })

  const method = checkoutInfoFixture().data.methods.wxpay
  const channels = { wxpay: method, alipay: method, a9: method }
  const enabled = { enabled: true, requires_bound_wallet: true }

  beforeEach(() => {
    authUser.id = 31
    routeState.query = {}
    localStorage.clear()
    setSessionAccessToken('local-only')
    getCheckoutInfo.mockReset()
    createOrder.mockReset()
  })

  const sessionToken = (id: number, sid: string, time: number) => {
    const payload = btoa(JSON.stringify({ user_id: id, sid, iat: time })).replace(/=+$/, '')
    return `header.${payload}.test`
  }

  it.each(['checkout', 'wallet'])('retains A9 on a same-session refresh during %s lookup', async phase => {
    setSessionAccessToken(sessionToken(31, 'first', 1))
    const refresh = () => setSessionAccessToken(sessionToken(31, 'first', 2), true)
    getCheckoutInfo.mockImplementation(async () => {
      if (phase === 'checkout') refresh()
      return checkoutInfoFixture({ methods: channels, a9: enabled })
    })
    const wallet = vi.spyOn(a9API, 'wallet').mockImplementation(async () => {
      if (phase === 'wallet') refresh()
      return { data: { bound: true, wallet: { network: 'mainnet', wallet_address: 'same-user' } } } as any
    })
    const wrapper = mountCheckout()
    try {
      await flushPromises()
      await wrapper.get('[data-channel=a9]').trigger('click')
      expect(wrapper.text()).toContain('same-user')
      expect(getCheckoutInfo).toHaveBeenCalledTimes(1)
      expect(wallet).toHaveBeenCalledTimes(1)
      expect(createOrder).not.toHaveBeenCalled()
    } finally {
      wrapper.unmount()
      wallet.mockRestore()
    }
  })

  it.each(['other user', 'new session', 'other tab', 'no session ID', 'invalid token'])(
    'discards the checkout on a refresh with %s', async mode => {
      setSessionAccessToken(sessionToken(31, 'first', 1))
      const wallet = vi.spyOn(a9API, 'wallet').mockRejectedValue(new Error('unexpected wallet lookup'))
      getCheckoutInfo.mockImplementation(async () => {
        if (mode === 'other tab') localStorage.setItem('a9_session_revision', 'new-login')
        const id = mode === 'other user' ? 32 : 31
        const sid = mode === 'no session ID' ? '' : mode === 'new session' ? 'second' : 'first'
        setSessionAccessToken(mode === 'invalid token' ? 'invalid' : sessionToken(id, sid, 2), true)
        return checkoutInfoFixture({ methods: channels, a9: enabled })
      })
      const wrapper = mountCheckout()
      try {
        await flushPromises()
        expect(wrapper.find('[data-channel=a9]').exists()).toBe(false)
        expect(wrapper.find('[data-channel=wxpay]').exists()).toBe(true)
        expect(wallet).not.toHaveBeenCalled()
        expect(createOrder).not.toHaveBeenCalled()
      } finally {
        wrapper.unmount()
        wallet.mockRestore()
      }
    },
  )

  it.each(['success', 'failure'])('clears A9 when a wallet lookup crosses sessions on %s', async result => {
    setSessionAccessToken(sessionToken(31, 'first', 1))
    getCheckoutInfo.mockResolvedValue(checkoutInfoFixture({ methods: channels, a9: enabled }))
    const wallet = vi.spyOn(a9API, 'wallet').mockImplementation(async () => {
      setSessionAccessToken(sessionToken(31, 'second', 2), true)
      if (result === 'failure') throw new Error('wallet unavailable')
      return { data: { bound: true, wallet: { network: 'mainnet', wallet_address: 'stale-wallet' } } } as any
    })
    const wrapper = mountCheckout()
    try {
      await flushPromises()
      expect(wallet).toHaveBeenCalledTimes(1)
      expect(wrapper.find('[data-channel=a9]').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('stale-wallet')
      expect(wrapper.find('[data-channel=wxpay]').exists()).toBe(true)
      expect(wrapper.find('[data-channel=alipay]').exists()).toBe(true)
      expect(createOrder).not.toHaveBeenCalled()
    } finally {
      wrapper.unmount()
      wallet.mockRestore()
    }
  })

  it.each(['missing flag', 'disabled', 'missing method', 'stale response'])(
    'keeps other methods and never queries a wallet when %s', async mode => {
      const wallet = vi.spyOn(a9API, 'wallet').mockRejectedValue(new Error('unexpected wallet lookup'))
      getCheckoutInfo.mockImplementation(async () => {
        if (mode === 'stale response') setSessionAccessToken('another-session')
        return checkoutInfoFixture({
          methods: mode === 'missing method' ? { wxpay: method, alipay: method } : channels,
          a9: mode === 'missing flag' ? undefined : { ...enabled, enabled: mode !== 'disabled' },
        })
      })
      const wrapper = mountCheckout()
      try {
        await flushPromises()
        expect(wrapper.find('[data-channel=a9]').exists()).toBe(false)
        expect(wrapper.find('[data-channel=wxpay]').exists()).toBe(true)
        expect(wrapper.find('[data-channel=alipay]').exists()).toBe(true)
        expect(wallet).not.toHaveBeenCalled()
        expect(createOrder).not.toHaveBeenCalled()
      } finally {
        wrapper.unmount()
        wallet.mockRestore()
      }
    },
  )

  it('discards the previous account’s checkout response after switching users', async () => {
    const wallet = vi.spyOn(a9API, 'wallet').mockRejectedValue(new Error('unexpected wallet lookup'))
    getCheckoutInfo.mockResolvedValue(checkoutInfoFixture({ methods: channels, a9: enabled }))
    const wrapper = mountCheckout()
    try {
      authUser.id = 32
      await flushPromises()
      expect(wrapper.find('[data-channel=a9]').exists()).toBe(false)
      expect(wallet).not.toHaveBeenCalled()
      expect(createOrder).not.toHaveBeenCalled()
    } finally {
      wrapper.unmount()
      wallet.mockRestore()
      authUser.id = 31
    }
  })

  it.each(['same tab', 'another tab'])('drops A9 after changing accounts in %s', async mode => {
    const wallet = vi.spyOn(a9API, 'wallet').mockResolvedValue({
      data: { bound: true, wallet: { network: 'mainnet', wallet_address: 'first-user' } },
    } as any)
    getCheckoutInfo.mockResolvedValue(checkoutInfoFixture({ methods: channels, a9: enabled }))
    const wrapper = mountCheckout()
    try {
      await flushPromises()
      await wrapper.get('[data-channel=a9]').trigger('click')
      expect(wrapper.text()).toContain('first-user')
      if (mode === 'same tab') authUser.id = 32
      else {
        localStorage.setItem('a9_session_revision', 'another-tab')
        window.dispatchEvent(new StorageEvent('storage', { key: 'a9_session_revision' }))
      }
      await flushPromises()
      expect(wrapper.text()).not.toContain('first-user')
      expect(wrapper.find('[data-channel=a9]').exists()).toBe(false)
      expect(wrapper.find('[data-channel=wxpay]').exists()).toBe(true)
      expect(createOrder).not.toHaveBeenCalled()
    } finally {
      wrapper.unmount()
      wallet.mockRestore()
      authUser.id = 31
    }
  })
})

describe('A9 checkout recovery', () => {
  it.each(['conflict', 'network timeout', 'missing invoice', 'wrong target', 'same pending order'])(
    'keeps the original order after %s', async mode => {
      routeState.path = '/purchase'
      routeState.query = {}
      localStorage.clear()
      setSessionAccessToken('local-test')
      const wallet = vi.spyOn(a9API, 'wallet').mockResolvedValue({
        data: { bound: true, wallet: { network: 'mainnet', wallet_raw: 'payer' } },
      } as any)
      getCheckoutInfo.mockResolvedValue(checkoutInfoFixture({
        methods: { a9: checkoutInfoFixture().data.methods.wxpay },
        a9: { enabled: true, cny_per_a9: '0.1', round_increment_raw: 1, requires_bound_wallet: true },
      }))
      showError.mockReset()
      createOrder.mockReset()
      if (mode === 'conflict') createOrder.mockRejectedValue({ status: 409, reason: 'A9_ORDER_PENDING' })
      else if (mode === 'network timeout') createOrder.mockRejectedValue({ status: 0, code: 'NETWORK_TIMEOUT' })
      else createOrder.mockResolvedValue({
        order_id: 17, out_trade_no: 'local', payment_type: 'a9',
        a9_payment: mode === 'missing invoice' ? null : {
          order_no: 'local', order_type: 'balance', network: 'mainnet', payer_wallet_raw: 'payer',
          payment_order_id: mode === 'wrong target' ? 18 : 17,
        },
      })
      const wrapper = shallowMount(PaymentView, {
        global: { stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          AmountInput: { template: `<button data-amount @click="$emit('update:modelValue', 10)" />` },
          A9PaymentDialog: { props: ['show', 'takeHandoff'], template: `<button v-if="show" :data-auto="!!takeHandoff" data-dismiss @click="$emit('close')" />` },
          Teleport: true, Transition: false,
        } },
      })
      try {
        await flushPromises()
        await wrapper.get('[data-amount]').trigger('click')
        const submit = wrapper.findAll('button').find(b => b.text().includes('payment.createOrder'))!
        await Promise.all([submit.trigger('click'), submit.trigger('click')])
        await flushPromises()
        expect(createOrder).toHaveBeenCalledTimes(1)
        if (mode === 'same pending order') {
          expect(wrapper.get('[data-dismiss]').attributes('data-auto')).toBe('true')
          await wrapper.get('[data-dismiss]').trigger('click')
          expect(wrapper.get('[data-testid="reopen-a9-payment"]').text()).toContain('查询')
        } else {
          expect(wrapper.find('[data-dismiss]').exists()).toBe(false)
          expect(showError).toHaveBeenCalledWith(expect.stringContaining('查询本人原单'))
          if (mode === 'conflict') expect(showError).toHaveBeenCalledWith(expect.stringContaining('已有待核对'))
        }
        await submit.trigger('click')
        await flushPromises()
        expect(createOrder).toHaveBeenCalledTimes(1)
        expect(wrapper.find('[data-dismiss]').exists()).toBe(mode === 'same pending order')
        if (mode === 'same pending order') expect(wrapper.get('[data-dismiss]').attributes('data-auto')).toBe('false')
      } finally {
        wallet.mockRestore()
        wrapper.unmount()
      }
    })
})
