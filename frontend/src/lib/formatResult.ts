const SIGNIFICANT_DIGITS = 15

export function formatResult(value: number): string {
  const rounded = Number(value.toPrecision(SIGNIFICANT_DIGITS))
  return String(Number.isFinite(rounded) ? rounded : value)
}