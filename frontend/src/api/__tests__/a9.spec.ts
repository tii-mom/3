import { describe, expect, it } from 'vitest'
import { formatA9Raw } from '../a9'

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
