export type ParseError = 'empty' | 'invalid' | 'not_finite'

export type ParseResult = { ok: true; value: number } | { ok: false; error: ParseError }

const PLAIN_DECIMAL = /^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$/

export function parseOperand(input: string): ParseResult {
  const text = input.trim()
  if (text === '') {
    return { ok: false, error: 'empty' }
  }
  if (!PLAIN_DECIMAL.test(text)) {
    return { ok: false, error: 'invalid' }
  }
  const value = Number(text)
  if (!Number.isFinite(value)) {
    return { ok: false, error: 'not_finite' }
  }
  return { ok: true, value }
}