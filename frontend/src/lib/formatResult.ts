// 15 significant digits is the most a double can round-trip for any decimal
// input, so it hides IEEE-754 noise (0.30000000000000004 -> 0.3) without
// changing values the user would recognise.
const SIGNIFICANT_DIGITS = 15

/**
 * Formats a backend result for display: rounded to 15 significant digits,
 * with no locale grouping. The raw value is shown separately (title attribute).
 */
export function formatResult(value: number): string {
  const rounded = Number(value.toPrecision(SIGNIFICANT_DIGITS))
  // Near Number.MAX_VALUE, rounding to 15 digits rounds *up* past the largest
  // double and becomes Infinity; fall back to the exact value in that case.
  return String(Number.isFinite(rounded) ? rounded : value)
}
