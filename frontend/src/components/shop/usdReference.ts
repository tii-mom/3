import { buildApiUrl } from '@/api/url'

interface Reference { date: string; usd_per_cny: number }
let request: Promise<Reference | null> | undefined
let next = 0

export function usdLabel(minor: number, rate: Reference | null, now: number) {
  if (!rate || !Number.isSafeInteger(minor) || minor <= 0 ||
    !Number.isFinite(rate.usd_per_cny) || rate.usd_per_cny < .05 || rate.usd_per_cny > .5 ||
    !/^\d{4}-\d{2}-\d{2}$/.test(rate.date)) return ''
  const day = Date.parse(rate.date)
  if (!Number.isFinite(day) || new Date(day).toISOString().slice(0, 10) !== rate.date ||
    day > now || now - day >= 5 * 86400000) return ''
  const cents = Math.round(minor * rate.usd_per_cny)
  return cents ? '≈ US$' + (cents / 100).toFixed(2) : '< US$0.01'
}

// One request per tab per interval, with no login, product or wallet data.
export function getReference(): Promise<Reference | null> {
  if (!request || Date.now() >= next) {
    next = Date.now() + 300000
    request = Promise.resolve().then(() => fetch(buildApiUrl('/public/shop/usd-reference'), {
      credentials: 'omit', referrerPolicy: 'no-referrer', signal: AbortSignal.timeout(4500)
    })).then(async r => r.ok ? (await r.json())?.data?.reference ?? null : null).catch(() => null)
  }
  return request
}
