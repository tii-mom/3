export function deliveryMethod(type?: string, mode?: string) {
  if (type === 'platform_usd_balance') return '自动发放到账户余额'
  if (mode === 'session_topup') return '提交资料后人工代充'
  if (mode === 'account_delivery' || mode === 'rental') return '提交邮箱后人工发货'
  return '人工发货'
}

export function deliveryProgress(status: string, fulfillment: string, product?: string, mode?: string, submitted = false) {
  if (['refunded', 'cancelled', 'failed', 'expired'].includes(status)) return ''
  const auto = product === 'platform_usd_balance'
  if (status === 'fulfilled' || fulfillment === 'fulfilled') return auto ? '已自动发放' : '已发货'
  if (fulfillment === 'failed') return '交付异常，请联系售后'
  if (status !== 'paid') return deliveryMethod(product, mode)
  if (auto) return '已收款，等待自动发放'
  if (!submitted && mode && mode !== 'manual') return '已收款，待提交资料'
  return '已收款，等待人工处理'
}
