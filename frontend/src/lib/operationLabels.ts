// Display names only: the list of operations and their arity always come from
// the API. Operand labels follow the backend's operand order.
const OPERATION_LABELS: Readonly<Record<string, string>> = {
  add: 'Add',
  subtract: 'Subtract',
  multiply: 'Multiply',
  divide: 'Divide',
  power: 'Power',
  sqrt: 'Square root',
  percentage: 'Percentage',
}

const OPERAND_LABELS: Readonly<Record<string, readonly string[]>> = {
  add: ['a', 'b'],
  subtract: ['a', 'b'],
  multiply: ['a', 'b'],
  divide: ['Dividend', 'Divisor'],
  power: ['Base', 'Exponent'],
  percentage: ['Percent', 'Of'],
  sqrt: ['a'],
}

// Lookups use Object.hasOwn so names like "toString" or "constructor" fall back
// instead of returning inherited Object.prototype members.

/** Friendly display name for an operation; unknown operations show their raw name. */
export function operationLabel(name: string): string {
  return Object.hasOwn(OPERATION_LABELS, name) ? OPERATION_LABELS[name] : name
}

/**
 * Labels for an operation's inputs, one per operand. Falls back to
 * "Operand 1", "Operand 2", … for unknown operations or when the API's arity
 * doesn't match the known labels, so the input count always follows the API.
 */
export function operandLabels(name: string, arity: number): readonly string[] {
  if (Object.hasOwn(OPERAND_LABELS, name) && OPERAND_LABELS[name].length === arity) {
    return OPERAND_LABELS[name]
  }
  return Array.from({ length: arity }, (_, i) => `Operand ${i + 1}`)
}
