/** Why an operand was rejected; each maps to its own field message in the UI. */
export type ParseError = 'empty' | 'invalid' | 'not_finite'

/** Result of {@link parseOperand}: the parsed number, or the reason it was rejected. */
export type ParseResult = { ok: true; value: number } | { ok: false; error: ParseError }

// Plain decimal with optional sign and exponent: "12", "-3.5", ".5", "5.", "+1e3".
// Stricter than Number()/parseFloat(), which accept "0x10", "Infinity" or "12abc".
const PLAIN_DECIMAL = /^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$/

/**
 * Validates and parses a user-typed operand. Surrounding whitespace is ignored;
 * values that overflow (e.g. "1e400") are rejected because JSON cannot carry Infinity.
 */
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
