// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { formatResult } from './formatResult'

// Rule (CLAUDE.md, Frontend design decisions > Result display):
// Number(x.toPrecision(15)), no toLocaleString.

describe('formatResult', () => {
  it('hides IEEE-754 noise', () => {
    expect(formatResult(0.1 + 0.2)).toBe('0.3')
  })

  it.each([
    [0, '0'],
    [42, '42'],
    [-7, '-7'],
    [12345678, '12345678'],
  ])('keeps integer %d as %j', (input, expected) => {
    expect(formatResult(input)).toBe(expected)
  })

  it.each([
    [-7.5, '-7.5'],
    [-(0.1 + 0.2), '-0.3'],
  ])('formats negative %d as %j', (input, expected) => {
    expect(formatResult(input)).toBe(expected)
  })

  it('rounds to 15 significant digits', () => {
    expect(formatResult(1 / 3)).toBe('0.333333333333333')
    expect(formatResult(123456789.123456789)).toBe('123456789.123457')
  })

  it('does not add thousands separators (no toLocaleString)', () => {
    expect(formatResult(1234567.5)).toBe('1234567.5')
  })

  it.each([
    [1e21, '1e+21'],
    [1.5e300, '1.5e+300'],
    [-1.5e300, '-1.5e+300'],
  ])('formats very large %d as %j', (input, expected) => {
    expect(formatResult(input)).toBe(expected)
  })

  it.each([
    [1e-7, '1e-7'],
    [0.000001, '0.000001'],
    [-1e-7, '-1e-7'],
    [5e-324, '5e-324'],
  ])('formats very small %d as %j', (input, expected) => {
    expect(formatResult(input)).toBe(expected)
  })

  // Rounding the largest finite doubles to 15 digits rounds *up* past
  // Number.MAX_VALUE, so Number(x.toPrecision(15)) becomes Infinity.
  // A finite backend result must never be displayed as "Infinity".
  it.each([Number.MAX_VALUE, -Number.MAX_VALUE])(
    'shows finite %d as a finite number, never "Infinity"',
    (input) => {
      const shown = formatResult(input)
      expect(shown).not.toMatch(/Infinity/)
      expect(Number.isFinite(Number(shown))).toBe(true)
    },
  )

  it('never shows "-0"', () => {
    expect(formatResult(-0)).toBe('0')
  })
})
