const OPERATION_LABELS: Record<string, string> = {
  add: 'Add',
  subtract: 'Subtract',
  multiply: 'Multiply',
  divide: 'Divide',
  power: 'Power',
  sqrt: 'Square root',
  percentage: 'Percentage',
}

const OPERAND_LABELS: Record<string, string[]> = {
  add: ['a', 'b'],
  subtract: ['a', 'b'],
  multiply: ['a', 'b'],
  divide: ['Dividend', 'Divisor'],
  power: ['Base', 'Exponent'],
  percentage: ['Percent', 'Of'],
  sqrt: ['a'],
}

export function operationLabel(name: string): string {
  return OPERATION_LABELS[name] ?? name
}

export function operandLabels(name: string, arity: number): string[] {
  const known = OPERAND_LABELS[name]
  if (known && known.length === arity) {
    return known
  }
  return Array.from({ length: arity }, (_, i) => `Operand ${i + 1}`)
}