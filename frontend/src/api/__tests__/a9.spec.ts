import { describe, expect, it } from 'vitest'
import { computeA9RawFromCNY, formatA9Raw } from '../a9'

describe('A9 atomic amount formatting', () => {
  it('formats whole and fractional A9 without floating point drift', () => {
    expect(formatA9Raw(1_470_000_000_000)).toBe('1,470')
    expect(formatA9Raw(1_234_000_000_000)).toBe('1,234')
    expect(formatA9Raw(10_000_000)).toBe('0.01')
    expect(formatA9Raw(1_000_000_001)).toBe('1.000000001')
    expect(formatA9Raw(0)).toBe('0')
    expect(formatA9Raw(null)).toBe('0')
  })
})

describe('A9 universal checkout CNY conversion', () => {
  it('matches the backend anchor and rounds raw units up to the increment', () => {
    expect(computeA9RawFromCNY(14700, '0.10', 10_000_000)).toBe(1_470_000_000_000)
    expect(computeA9RawFromCNY(10000, '0.10', 10_000_000)).toBe(1_000_000_000_000)
    expect(computeA9RawFromCNY(100, '0.03', 10_000_000)).toBe(33_340_000_000)
    expect(computeA9RawFromCNY(39900, '0.10', 10_000_000)).toBe(3_990_000_000_000)
    expect(computeA9RawFromCNY(14700, '0.03', 10_000_000)).toBe(4_900_000_000_000)
  })

  it('rejects zero, invalid and out-of-range inputs', () => {
    expect(computeA9RawFromCNY(0, '0.10', 10_000_000)).toBe(0)
    expect(computeA9RawFromCNY(100, '0', 10_000_000)).toBe(0)
    expect(computeA9RawFromCNY(100, 'abc', 10_000_000)).toBe(0)
    expect(computeA9RawFromCNY(100, '0.10', 0)).toBe(0)
    expect(computeA9RawFromCNY(9_000_000_000_000_000, '0.000001', 10_000_000)).toBe(0)
  })
})
