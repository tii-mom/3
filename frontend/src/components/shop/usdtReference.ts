import { buildApiUrl } from '@/api/url'

// Matches the explicit admin setting. An empty string disables the hint.
export function validUsdtRate(value: unknown): value is string {
  return typeof value === 'string' && /^(0|[1-9]\d{0,6})(\.\d{1,12})?$/.test(value) && /[1-9]/.test(value)
}

export async function readUsdtRate(): Promise<string> {
  const response = await fetch(buildApiUrl('/public/shop/a9-usdt-reference'), {
    credentials: 'omit', referrerPolicy: 'no-referrer', cache: 'no-store', signal: AbortSignal.timeout(4500)
  })
  const rate = response.ok ? (await response.json())?.data?.usdt_per_a9 : undefined
  if (rate === '' || validUsdtRate(rate)) return rate
  throw new Error('USDT 参考价暂时不可用')
}

// Multiply the *quoted* nano-A9 amount (including overrides and rounding)
// by the decimal rate. Never infer A9 from a product's fiat price.
export function usdtLabel(raw: number | undefined, rate: string): string {
  if (!raw || !Number.isSafeInteger(raw) || raw <= 0 || !validUsdtRate(rate)) return ''
  const [whole, fraction = ''] = rate.split('.')
  const numerator = BigInt(raw) * BigInt(whole + fraction)
  const divisor = 10n ** BigInt(3 + fraction.length) // nano-A9 to micro-USDT
  if (numerator < divisor) return '< 0.000001 USDT'
  const micro = (numerator + divisor / 2n) / divisor
  const digits = (micro % 1000000n).toString().padStart(6, '0').replace(/0+$/, '').padEnd(2, '0')
  return '≈ ' + (micro / 1000000n).toString() + '.' + digits + ' USDT'
}
