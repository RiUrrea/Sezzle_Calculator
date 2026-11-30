// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { parseOperand } from './parseOperand'

// Rule (CLAUDE.md, Frontend design decisions > Input validation):
// trimmed, non-empty, plain decimal with optional exponent, finite.

describe('parseOperand: valid input', () => {
  it.each([
    // [input, expected value, description]
    ['0', 0, 'zero'],
    ['42', 42, 'positive integer'],
    ['-7', -7, 'negative integer'],
    ['3.14', 3.14, 'decimal'],
    ['-0.5', -0.5, 'negative decimal'],
    ['.5', 0.5, 'leading dot'],
    ['-.5', -0.5, 'negative with leading dot'],
    ['5.', 5, 'trailing dot'],
    ['+5', 5, 'leading plus'],
    ['+.5', 0.5, 'leading plus with leading dot'],
    ['1e3', 1000, 'exponent'],
    ['-2.5E-4', -0.00025, 'negative mantissa, uppercase E, negative exponent'],
    ['1e+3', 1000, 'explicit positive exponent sign'],
    ['  12  ', 12, 'surrounding spaces'],
    ['\t-3.5\n', -3.5, 'surrounding tabs and newlines'],
  ])('%j -> %d (%s)', (input, expected) => {
    expect(parseOperand(input)).toEqual({ ok: true, value: expected })
  })
})

describe('parseOperand: invalid input', () => {
  it.each([
    // [input, expected error, reason]
    ['', 'empty', 'nothing entered'],
    ['   ', 'empty', 'only whitespace is empty after trimming'],
    ['12abc', 'invalid', 'trailing garbage (parseFloat would accept it as 12)'],
    ['0x10', 'invalid', 'hex literal (Number would accept it as 16)'],
    ['Infinity', 'invalid', 'not a plain decimal (JSON.stringify would send null)'],
    ['-Infinity', 'invalid', 'not a plain decimal'],
    ['NaN', 'invalid', 'not a number'],
    ['1,5', 'invalid', 'comma is not a decimal separator'],
    ['--1', 'invalid', 'double sign'],
    ['1e', 'invalid', 'exponent without digits'],
    ['.', 'invalid', 'dot without digits'],
    ['-', 'invalid', 'sign without digits'],
    ['1 2', 'invalid', 'inner whitespace'],
    ['1e400', 'not_finite', 'syntactically valid but overflows to Infinity'],
    ['-1e400', 'not_finite', 'syntactically valid but overflows to -Infinity'],
  ])('%j -> %s (%s)', (input, expected) => {
    expect(parseOperand(input)).toEqual({ ok: false, error: expected })
  })
})
