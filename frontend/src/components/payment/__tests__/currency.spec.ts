import { describe, expect, it } from 'vitest'
import { currencySymbol, formatPaymentAmount, previewConvertedAmount } from '../currency'

describe('formatPaymentAmount', () => {
  it('uses the currency default fraction digits', () => {
    expect(formatPaymentAmount(100, 'JPY', 'en-US')).not.toContain('.00')
    expect(formatPaymentAmount(100, 'KRW', 'en-US')).not.toContain('.00')
    expect(formatPaymentAmount(100, 'HKD', 'en-US')).toContain('.00')
  })
})

describe('currencySymbol', () => {
  it('maps common payment currencies and falls back safely', () => {
    expect(currencySymbol('USD')).toBe('$')
    expect(currencySymbol('cny')).toBe('¥')
    expect(currencySymbol('EUR')).toBe('€')
    expect(currencySymbol('')).toBe('¥')
    expect(currencySymbol('XYZ')).toBe('XYZ')
  })
})

describe('previewConvertedAmount', () => {
  it.each([
    [10.7, 0.15, 1.61], [10.25, 7.1, 72.78], [10, 0.10049, 1],
    [10, 0.1005, 1.01], [50000, 1e-7, 0.01], [0, 2, 0],
    [1, NaN, 0], [Infinity, 1, 0],
  ])('converts %d at %d using decimal cents', (amount, rate, expected) => {
    expect(previewConvertedAmount(amount, rate)).toBe(expected)
  })
})
